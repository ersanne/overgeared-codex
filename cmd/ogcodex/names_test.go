package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"overgeared-codex/internal/claude"
	"overgeared-codex/internal/corpus"
	"overgeared-codex/internal/jsonfile"
	"overgeared-codex/internal/library"
	"overgeared-codex/internal/names"
	"overgeared-codex/internal/novel"
	"overgeared-codex/internal/store"
)

// buildBook writes results in which a chapter lists the given characters,
// runs the build command on them and returns the database.
func buildBook(t *testing.T, chapters map[int][]string) string {
	t.Helper()
	dir := t.TempDir()
	for n, characters := range chapters {
		x := novel.Extraction{Chapter: n, Prompt: "p"}
		for _, name := range characters {
			named := name != "the narrator"
			// A name can have its kind in front, as in "place:Saltmere".
			kind, rest, ok := strings.Cut(name, ":")
			if !ok {
				kind, rest = "character", name
			}
			x.Entities = append(x.Entities, novel.CheckedEntity{Entity: novel.Entity{Name: rest, Named: named, Kind: kind}})
		}
		if err := jsonfile.Write(corpus.Path(filepath.Join(dir, "results"), n), x); err != nil {
			t.Fatal(err)
		}
	}
	db := filepath.Join(dir, "codex.db")
	if err := runBuild(context.Background(), []string{"-data", dir, "-results", filepath.Join(dir, "results"), "-db", db}); err != nil {
		t.Fatal(err)
	}
	return db
}

func openBook(t *testing.T, db string) (*library.Library, *names.Book) {
	t.Helper()
	s, err := store.Open(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	book, err := s.Book(context.Background(), store.AllChapters)
	if err != nil {
		t.Fatal(err)
	}
	l, err := library.Of(context.Background(), s)
	if err != nil {
		t.Fatal(err)
	}
	return l, book
}

func TestResolveKeepsWhatWasAnswered(t *testing.T) {
	db := buildBook(t, map[int][]string{
		1: {"Tobben", "Sela", "Maren", "Zaira", "Orlin", "Quill", "Hester", "Bramble", "Wick"},
		2: {"Lord Tobben", "Lady Sela", "Sir Maren", "Dame Zaira", "King Orlin", "Lord Quill", "Lady Hester", "Sir Bramble", "Old Wick"},
	})
	s, book := openBook(t, db)

	// The API fails once, then answers "unsure" to every pair.
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		if calls == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		var body struct {
			Messages []struct{ Content []struct{ Text string } }
		}
		json.NewDecoder(r.Body).Decode(&body)
		var answers []map[string]any
		for i := range regexp.MustCompile(`(?m)^Pair \d+:`).FindAllString(body.Messages[0].Content[0].Text, -1) {
			answers = append(answers, map[string]any{"pair": i + 1, "reason": "too little is said", "verdict": "unsure", "how": "none", "chapter": 0})
		}
		text, _ := json.Marshal(map[string]any{"answers": answers})
		json.NewEncoder(w).Encode(map[string]any{
			"id": "msg_1", "type": "message", "role": "assistant", "model": "claude-sonnet-5-6", "stop_reason": "end_turn",
			"content": []any{map[string]any{"type": "text", "text": string(text)}}, "usage": map[string]any{"input_tokens": 10, "output_tokens": 5},
		})
	}))
	defer srv.Close()
	model := claude.Model{Client: anthropic.NewClient(option.WithBaseURL(srv.URL), option.WithAPIKey("test"), option.WithMaxRetries(0)), Name: "claude-sonnet-5-6", Effort: "medium"}

	questions := book.Questions(book.Candidates())
	if len(questions) != 2 {
		t.Fatalf("got %d requests, want 2", len(questions))
	}
	// One at a time, so that the request that fails is the first.
	if err := resolve(context.Background(), s, book, model, questions[:1]); err == nil || !strings.Contains(err.Error(), "1 of 1 requests failed") {
		t.Errorf("got error %v, want one that counts the failed request", err)
	}
	if err := resolve(context.Background(), s, book, model, questions[1:]); err != nil {
		t.Fatal(err)
	}
	_, book = openBook(t, db)
	if left := len(book.Candidates()); left != len(questions[0].Pairs) {
		t.Errorf("%d pairs are left, want the %d of the failed request", left, len(questions[0].Pairs))
	}
}

func TestDecideAndNames(t *testing.T) {
	db := buildBook(t, map[int][]string{1: {"Maren"}, 2: {"Pale Nova"}, 9: {"Zaira"}})
	run := func(args ...string) error {
		return runDecide(context.Background(), append([]string{"-db", db}, args...))
	}
	if err := run("same", "Maren", "Nobody"); err == nil {
		t.Error("a name that no chapter lists: got no error")
	}
	if err := run("-from", "5", "same", "Maren", "Pale Nova (character)"); err != nil {
		t.Fatal(err)
	}
	_, book := openBook(t, db)
	for upto, want := range map[int]int{1: 1, 4: 2, 5: 1, 9: 2} {
		if entities, _ := book.Entities(upto); len(entities) != want {
			t.Errorf("chapter %d: got %d entities, want %d", upto, len(entities), want)
		}
	}
	if err := runNames(context.Background(), []string{"-db", db}); err == nil {
		t.Error("names without -upto: got no error")
	}
}

func TestKind(t *testing.T) {
	db := buildBook(t, map[int][]string{1: {"Maren"}, 2: {"Pale Nova"}})
	run := func(args ...string) error {
		return runKind(context.Background(), append([]string{"-db", db}, args...))
	}
	for _, args := range [][]string{{"Maren"}, {"Maren", "dragon"}, {"Nobody", "monster"}, {"-clear", "Maren", "monster"}} {
		if err := run(args...); err == nil {
			t.Errorf("%v: got no error", args)
		}
	}
	for _, step := range []struct {
		args []string
		want string
	}{{[]string{"Maren", "monster"}, "monster"}, {[]string{"-clear", "Maren"}, "character"}} {
		if err := run(step.args...); err != nil {
			t.Fatal(err)
		}
		_, book := openBook(t, db)
		if got := book.Kind(names.Of("Maren", "character")); got != step.want {
			t.Errorf("%v: got the kind %s, want %s", step.args, got, step.want)
		}
	}
}

func TestUnsurePairsDoNotSpoil(t *testing.T) {
	db := buildBook(t, map[int][]string{1: {"Maren"}, 2: {"Mare", "Sela"}, 9: {"Sella"}})
	s, book := openBook(t, db)
	pair := func(a, b string, seen int) names.Decision {
		return names.Decision{Pair: names.NewPair(names.Of(a, "character"), names.Of(b, "character")),
			Verdict: names.Unsure, By: names.ByModel, Reason: "reason about " + a, Seen: seen}
	}
	if err := s.Decide(context.Background(), pair("Maren", "Mare", 7), pair("Sela", "Sella", 9)); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		upto        int
		shown, kept []string
	}{
		{2, []string{"Mare (character)"}, []string{"Sella", "reason"}},
		{7, []string{"reason about Maren"}, []string{"Sella"}},
		{9, []string{"reason about Maren", "Sella (character)", "reason about Sela"}, nil},
	} {
		var out bytes.Buffer
		if err := printUnsure(context.Background(), &out, s, book, tt.upto); err != nil {
			t.Fatal(err)
		}
		for _, text := range tt.shown {
			if !strings.Contains(out.String(), text) {
				t.Errorf("chapter %d: %q is missing from %q", tt.upto, text, out.String())
			}
		}
		for _, text := range tt.kept {
			if strings.Contains(out.String(), text) {
				t.Errorf("chapter %d: %q is shown in %q", tt.upto, text, out.String())
			}
		}
	}
}

func TestNarratorIsSettledPerChapter(t *testing.T) {
	db := buildBook(t, map[int][]string{1: {"the narrator"}, 2: {"Maren"}, 3: {"the narrator"}, 9: {"the narrator", "Orlin"}})
	run := func(args ...string) error {
		return runNarrator(context.Background(), append([]string{"-db", db}, args...))
	}
	unsettled := func(want ...int) {
		t.Helper()
		if _, book := openBook(t, db); !slices.Equal(book.Unsettled(), want) {
			t.Errorf("unsettled: got %v, want %v", book.Unsettled(), want)
		}
	}
	unsettled(1, 3, 9)
	if err := run("-chapters", "1-3", "Maren"); err != nil {
		t.Fatal(err)
	}
	unsettled(9)
	if err := run("-chapters", "9", "Orlin"); err != nil {
		t.Fatal(err)
	}
	_, book := openBook(t, db)
	entities, _ := book.Entities(9)
	if len(entities) != 2 || entities[0].Name != "Maren" || entities[0].Chapters != 3 || entities[1].Name != "Orlin" {
		t.Errorf("got %+v, want Maren in three chapters, and Orlin", entities)
	}
	if err := run("-chapters", "3", "-clear"); err != nil {
		t.Fatal(err)
	}
	unsettled(3)

	for name, args := range map[string][]string{
		"a chapter without a narrator": {"-chapters", "2", "Maren"},
		"an unknown name":              {"-chapters", "3", "Nobody"},
		"no name":                      {"-chapters", "3"},
		"no chapters":                  {"Maren"},
	} {
		if err := run(args...); err == nil {
			t.Errorf("%s: got no error", name)
		}
	}
	if err := runDecide(context.Background(), []string{"-db", db, "same", "the narrator", "Maren"}); err == nil || !strings.Contains(err.Error(), "narrator command") {
		t.Errorf("decide on the narrator: got %v, want an error that names the command", err)
	}
}
