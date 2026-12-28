package review

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"

	"overgeared-codex/internal/corpus"
	"overgeared-codex/internal/eval"
	"overgeared-codex/internal/jsonfile"
	"overgeared-codex/internal/novel"
	"overgeared-codex/internal/textmatch"
)

// The chapter holds characters that take two UTF-16 code units, so that
// positions in bytes, in characters and in code units all differ.
const text = "Maren laughed. \U0001F525\U0001F525 \u201cLevel: 14,\u201d the window said.\n\nHer strength rose to 12 that day."

// site sets up a chapter, one run and a server on them.
func site(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	dir := t.TempDir()
	chapters, run, gold := filepath.Join(dir, "chapters"), filepath.Join(dir, "run-a"), filepath.Join(dir, "gold")
	if err := corpus.Save(chapters, corpus.Chapter{Number: 7, Text: text}); err != nil {
		t.Fatal(err)
	}
	x := novel.Extraction{
		Chapter: 7,
		Entities: []novel.CheckedEntity{
			{Entity: novel.Entity{Name: "Maren", Named: true, Kind: "character"}},
			{Entity: novel.Entity{Name: "Mara", Named: true, Kind: "character"}},
		},
		Events: []novel.CheckedEvent{
			{Event: novel.Event{Type: "stat", Subject: "Maren", Time: "now", Evidence: "\"Level: 14,\" the window said.",
				Values: []novel.Value{{Attribute: "level", Value: "14", Kind: "absolute"}}}},
		},
	}
	if err := jsonfile.Write(corpus.Path(run, 7), x); err != nil {
		t.Fatal(err)
	}
	s := &Server{Chapters: chapters, Gold: gold, Runs: eval.Sources([]string{run}), Numbers: []int{7}}
	if err := s.Check(); err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer(s.Handler())
	t.Cleanup(web.Close)
	return web, gold
}

func get(t *testing.T, url string) chapterView {
	t.Helper()
	res, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	return decode(t, res)
}

func post(t *testing.T, url string, body any) *http.Response {
	t.Helper()
	data, _ := json.Marshal(body)
	res, err := http.Post(url, "application/json", strings.NewReader(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func decode(t *testing.T, res *http.Response) chapterView {
	t.Helper()
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status %s", res.Status)
	}
	var view chapterView
	if err := json.NewDecoder(res.Body).Decode(&view); err != nil {
		t.Fatal(err)
	}
	return view
}

// slice cuts s the way a browser does, by UTF-16 code units.
func slice(s string, span [2]int) string {
	return string(utf16.Decode(utf16.Encode([]rune(s))[span[0]:span[1]]))
}

func find(t *testing.T, view chapterView, kind, subject string) itemView {
	t.Helper()
	for _, item := range view.Items {
		if item.Item.Kind == kind && item.Item.Subject == subject {
			return item
		}
	}
	t.Fatalf("no %s of %q among %d items", kind, subject, len(view.Items))
	return itemView{}
}

func TestReview(t *testing.T) {
	web, gold := site(t)
	base := web.URL + "/api/chapters/7"

	view := get(t, base)
	if view.Text != text || len(view.Runs) != 1 || view.Runs[0] != "run-a" {
		t.Fatalf("view of the chapter: runs %v, %d characters", view.Runs, len(view.Text))
	}
	level := find(t, view, eval.Value, "Maren")
	if level.Value == nil || slice(text, *level.Value) != "14" {
		t.Errorf("the value is at %v, which is not the 14", level.Value)
	}
	if len(level.Evidence) != 1 || slice(text, level.Evidence[0]) != "\u201cLevel: 14,\u201d the window said." {
		t.Errorf("the quote is at %v", level.Evidence)
	}
	if level.Verdict != "" {
		t.Errorf("an unjudged value has the verdict %q", level.Verdict)
	}
	// The chapter decides the names.
	if v := find(t, view, eval.Name, "Maren").Verdict; v != eval.Right {
		t.Errorf("a name of the chapter has the verdict %q", v)
	}
	if v := find(t, view, eval.Name, "Mara").Verdict; v != eval.Wrong {
		t.Errorf("a name that the chapter lacks has the verdict %q", v)
	}

	view = decode(t, post(t, base+"/verdict", map[string]any{"item": level.Item, "verdict": eval.Right}))
	if v := find(t, view, eval.Value, "Maren").Verdict; v != eval.Right {
		t.Errorf("after judging it right, the value has the verdict %q", v)
	}

	// Add the value that the run missed, selected in the browser's units.
	units := utf16.Encode([]rune(text))
	start := len(utf16.Encode([]rune(text[:strings.Index(text, "12")])))
	if string(utf16.Decode(units[start:start+2])) != "12" {
		t.Fatal("the test selects the wrong characters")
	}
	added := map[string]any{"kind": "value", "subject": "Maren", "attribute": "strength", "value": "12", "change": "absolute", "time": "now"}
	view = decode(t, post(t, base+"/items", map[string]any{"item": added, "start": start, "end": start + 2}))
	var strength itemView
	for _, item := range view.Items {
		if item.Item.Attribute == "strength" {
			strength = item
		}
	}
	if strength.Value == nil || slice(text, *strength.Value) != "12" || strength.Source != "added" || strength.Verdict != eval.Right {
		t.Errorf("the added value: %+v", strength)
	}

	// The answer key on disk holds both values, and the run found one.
	key, err := eval.Load(gold, 7, textOf(t))
	if err != nil {
		t.Fatal(err)
	}
	run, _, err := eval.Sources([]string{filepath.Join(filepath.Dir(gold), "run-a")})[0].Run(7, textOf(t))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := key.Score(run.Claims, textOf(t))[eval.Value], (eval.Count{Right: 1, Needed: 2, Missed: 1}); got != want {
		t.Errorf("score of the run: %+v, want %+v", got, want)
	}

	var list []struct{ Number, Items, Todo int }
	res, err := http.Get(web.URL + "/api/chapters")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if err := json.NewDecoder(res.Body).Decode(&list); err != nil || len(list) != 1 || list[0].Number != 7 || list[0].Items != 4 || list[0].Todo != 0 {
		t.Errorf("list of chapters: %+v, %v", list, err)
	}
}

func TestReviewRefuses(t *testing.T) {
	web, _ := site(t)
	base := web.URL + "/api/chapters/7"
	value := map[string]any{"kind": "value", "subject": "Maren", "attribute": "strength", "value": "12", "change": "absolute", "time": "now"}

	tests := []struct {
		name string
		res  func() *http.Response
		want int
	}{
		{"a chapter that is not under review", func() *http.Response { r, _ := http.Get(web.URL + "/api/chapters/8"); return r }, http.StatusBadRequest},
		{"a form post from another page", func() *http.Response {
			r, _ := http.Post(base+"/verdict", "text/plain", strings.NewReader(`{"item":{"kind":"name","subject":"Maren"},"verdict":"wrong"}`))
			return r
		}, http.StatusUnsupportedMediaType},
		{"an unknown verdict", func() *http.Response {
			return post(t, base+"/verdict", map[string]any{"item": map[string]any{"kind": "name", "subject": "Maren"}, "verdict": "maybe"})
		}, http.StatusBadRequest},
		{"a value without a selection", func() *http.Response { return post(t, base+"/items", map[string]any{"item": value}) }, http.StatusBadRequest},
		{"a name that the chapter lacks", func() *http.Response {
			return post(t, base+"/items", map[string]any{"item": map[string]any{"kind": "name", "subject": "Tobben"}})
		}, http.StatusBadRequest},
		{"an attribute of an unjudged value", func() *http.Response {
			return post(t, base+"/attribute", map[string]any{"item": value, "attribute": "strength", "wrong": true})
		}, http.StatusBadRequest},
	}
	for _, tt := range tests {
		res := tt.res()
		if res == nil {
			t.Fatalf("%s: no response", tt.name)
		}
		res.Body.Close()
		if res.StatusCode != tt.want {
			t.Errorf("%s: status %d, want %d", tt.name, res.StatusCode, tt.want)
		}
	}
}

func TestUnits(t *testing.T) {
	u := newUnits("a\U0001F525\u00e9z")
	// Bytes: a at 0, the flame at 1-4, the accented e at 5-6, z at 7.
	for b, want := range map[int]int{0: 0, 1: 1, 5: 3, 7: 4, 8: 5} {
		if got := u.fromByte(b); got != want {
			t.Errorf("fromByte(%d) = %d, want %d", b, got, want)
		}
		if got := u.toByte(want); got != b {
			t.Errorf("toByte(%d) = %d, want %d", want, got, b)
		}
	}
}

func textOf(t *testing.T) textmatch.Text {
	t.Helper()
	return textmatch.NewText(text)
}

func TestReviewOfModelVerdicts(t *testing.T) {
	web, gold := site(t)
	base := web.URL + "/api/chapters/7"
	level := find(t, get(t, base), eval.Value, "Maren").Item

	// A model judges the level wrong and proposes the strength.
	chapter := textmatch.NewText(text)
	key, err := eval.Load(gold, 7, chapter)
	if err != nil {
		t.Fatal(err)
	}
	strength := eval.Item{Kind: eval.Value, Subject: "Maren", Attribute: "strength", Value: "12", Change: "absolute", Time: "now"}
	if _, err := key.Apply("judge-1", []eval.Suggestion{
		{Item: level, Verdict: eval.Wrong, Note: "the window is another's"},
		{Item: strength, Verdict: eval.Right, Missed: true, Quote: "Her strength rose to 12 that day."},
	}, chapter); err != nil {
		t.Fatal(err)
	}
	if err := key.Save(gold); err != nil {
		t.Fatal(err)
	}

	view := get(t, base)
	judged := find(t, view, eval.Value, "Maren")
	if judged.Verdict != eval.Wrong || judged.Source != eval.ByModel || judged.Model != eval.Wrong || judged.Note == "" || !judged.Todo || judged.Sample {
		t.Errorf("the value the model judged: %+v", judged)
	}
	var proposed itemView
	for _, item := range view.Items {
		if item.Source == eval.Proposed {
			proposed = item
		}
	}
	if proposed.Verdict != "" || !proposed.Todo || proposed.Value == nil || slice(text, *proposed.Value) != "12" {
		t.Fatalf("the value the model proposed: %+v", proposed)
	}

	// The reviewer disagrees with the verdict and agrees to the proposal.
	decode(t, post(t, base+"/verdict", map[string]any{"item": judged.Item, "verdict": eval.Right}))
	view = decode(t, post(t, base+"/verdict", map[string]any{"item": proposed.Item, "verdict": eval.Right}))
	for _, item := range view.Items {
		if item.Item.Kind != eval.Value {
			continue
		}
		want := eval.ByPerson
		if item.Item.Attribute == "strength" {
			want = eval.Added
		}
		if item.Verdict != eval.Right || item.Source != want || item.Todo || item.Model == "" {
			t.Errorf("after the reviewer decided: %+v", item)
		}
	}

	res, err := http.Get(web.URL + "/api/chapters")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var list []struct{ Number, Items, Todo int }
	if err := json.NewDecoder(res.Body).Decode(&list); err != nil || len(list) != 1 || list[0].Todo != 0 {
		t.Errorf("chapter list: %+v, %v", list, err)
	}
}

func TestReviewOfTheSample(t *testing.T) {
	web, gold := site(t)
	base := web.URL + "/api/chapters/7"
	level := find(t, get(t, base), eval.Value, "Maren").Item

	chapter := textmatch.NewText(text)
	key, err := eval.Load(gold, 7, chapter)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := key.Apply("judge-1", []eval.Suggestion{{Item: level, Verdict: eval.Right}}, chapter); err != nil {
		t.Fatal(err)
	}
	// Which verdicts are drawn depends on the item, so draw this one by hand.
	for i := range key.Judgments {
		if key.Judgments[i].Source == eval.ByModel {
			key.Judgments[i].Check = true
		}
	}
	if err := key.Save(gold); err != nil {
		t.Fatal(err)
	}

	counts := func() (todo, sample int) {
		res, err := http.Get(web.URL + "/api/chapters")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var list []struct{ Todo, Sample int }
		if err := json.NewDecoder(res.Body).Decode(&list); err != nil || len(list) != 1 {
			t.Fatalf("chapter list: %+v, %v", list, err)
		}
		return list[0].Todo, list[0].Sample
	}
	if item := find(t, get(t, base), eval.Value, "Maren"); !item.Sample || !item.Todo {
		t.Errorf("the drawn verdict: %+v", item)
	}
	if todo, sample := counts(); todo != 1 || sample != 1 {
		t.Errorf("before the check: %d to do, %d of the sample", todo, sample)
	}

	view := decode(t, post(t, base+"/verdict", map[string]any{"item": level, "verdict": eval.Right}))
	if item := find(t, view, eval.Value, "Maren"); item.Sample || item.Todo || item.Source != eval.ByPerson {
		t.Errorf("the checked verdict: %+v", item)
	}
	if todo, sample := counts(); todo != 0 || sample != 0 {
		t.Errorf("after the check: %d to do, %d of the sample", todo, sample)
	}
}
