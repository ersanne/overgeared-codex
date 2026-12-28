package extract

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"overgeared-codex/internal/corpus"
	"overgeared-codex/internal/novel"
)

var chapter = corpus.Chapter{
	Number: 12,
	Text: "Maren lifted the hammer and struck the ingot.\n\n" +
		"[Your level has risen to 14.]\n\n[Strength +2]\n\n" +
		"\u201cYou still swing like a farmer,\u201d Old Tobben said. Mare ignored him.",
}

// fakeAPI answers every request with reply and records the request.
type fakeAPI struct {
	reply  map[string]any
	header http.Header
	body   map[string]any
}

func (f *fakeAPI) extractor(t *testing.T) Extractor {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.header = r.Header
		data, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(data, &f.body); err != nil {
			t.Errorf("request body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(f.reply)
	}))
	t.Cleanup(srv.Close)
	return Extractor{
		Client: anthropic.NewClient(option.WithBaseURL(srv.URL), option.WithAPIKey("test"), option.WithMaxRetries(0)),
		Model:  "claude-opus-5-6",
		Effort: "medium",
	}
}

func message(stopReason string, out any) map[string]any {
	content := []any{}
	if out != nil {
		text, _ := json.Marshal(out)
		content = append(content, map[string]any{"type": "text", "text": string(text)})
	}
	return map[string]any{
		"id": "msg_1", "type": "message", "role": "assistant", "model": "claude-opus-5-6",
		"content": content, "stop_reason": stopReason, "stop_sequence": nil,
		"usage": map[string]any{
			"input_tokens": 300, "output_tokens": 200,
			"cache_creation_input_tokens": 0, "cache_read_input_tokens": 900,
		},
	}
}

func event(subject, evidence string) novel.Event {
	return novel.Event{
		Type: "stat", Subject: subject, Source: "system", Time: "now",
		Values: []novel.Value{
			{Attribute: "level", Value: "14", Kind: "absolute"},
			{Attribute: "strength", Value: "+2", Kind: "change"},
		},
		Summary: subject + " reaches level 14.", Evidence: evidence,
	}
}

func TestExtractFlagsWhatTheChapterDoesNotSupport(t *testing.T) {
	api := &fakeAPI{reply: message("end_turn", novel.Output{
		Entities: []novel.Entity{
			{Name: "Maren", Named: true, Kind: "character", Aliases: []string{"Mare"}},
			{Name: "Old Tobben", Named: true, Kind: "character", Aliases: []string{"Tobben the Smith"}},
			{Name: "Ironvale", Named: true, Kind: "place"},
			// A description of an unnamed entity need not be in the text.
			{Name: "Maren's hammer", Kind: "item", Aliases: []string{"the hammer", "the sledge"}},
		},
		Events: []novel.Event{
			// A quote may span lines of the chapter.
			event("Maren", "[Your level has risen to 14.] [Strength +2]"),
			// Straight quotes and different spacing still match the text.
			{Type: "comparison", Subject: "Maren", Source: "speech", Evidence: `"You still swing like a  farmer," Old Tobben said.`},
			event("Maren", "[Your level has risen to 14.] [Strength +2] [Agility +1]"),
			event("Grid", "[Your level has risen to 14.] [Strength +2]"),
			{Type: "item", Subject: "Maren", Object: "Maren's hammer", Evidence: "Maren lifted the hammer"},
			{Type: "combat", Subject: "Maren", Object: "the ingot", Evidence: "struck the ingot"},
			{Type: "stat", Subject: "Ironvale", Owner: "Orlin", Evidence: "Maren lifted the hammer"},
		},
	})}

	got, err := api.extractor(t).Extract(context.Background(), chapter, "")
	if err != nil {
		t.Fatal(err)
	}

	var problems [][]string
	for _, e := range got.Entities {
		problems = append(problems, e.Problems)
	}
	for _, e := range got.Events {
		problems = append(problems, e.Problems)
	}
	want := [][]string{
		nil,
		{`alias "Tobben the Smith" not in chapter`},
		{"name not in chapter"},
		{`alias "the sledge" not in chapter`},
		nil,
		nil,
		{"evidence not in chapter"},
		{"subject not in entity list"},
		nil,
		{"object not in entity list", "combat without one outcome of won, lost, draw or unresolved"},
		{"owner not in entity list", "owner on an event whose subject is no skill", "stat without values"},
	}
	if !reflect.DeepEqual(problems, want) {
		t.Errorf("problems:\n got %q\nwant %q", problems, want)
	}
	if got.Flagged() != 7 {
		t.Errorf("flagged: got %d, want 7", got.Flagged())
	}
	if got, want := got.Events[0].Values, event("", "").Values; !reflect.DeepEqual(got, want) {
		t.Errorf("values: got %+v, want %+v", got, want)
	}

	if got.Chapter != 12 || got.Model != "claude-opus-5-6" || got.Effort != "medium" || len(got.Prompt) != 12 || got.Previous {
		t.Errorf("metadata: got %+v", got)
	}
	if body, _ := json.Marshal(api.body["messages"]); strings.Contains(string(body), "previous_chapter_ending") {
		t.Error("request holds a previous chapter block although there is no previous chapter")
	}
	if want := (novel.Usage{Input: 300, CacheRead: 900, Output: 200}); got.Usage != want {
		t.Errorf("usage: got %+v, want %+v", got.Usage, want)
	}
}

func TestExtractRequest(t *testing.T) {
	api := &fakeAPI{reply: message("end_turn", novel.Output{})}
	previous := "An early paragraph. " + strings.Repeat("x", previousChars) + "\n\nThe forge was cold that morning."

	got, err := api.extractor(t).Extract(context.Background(), chapter, previous)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Previous {
		t.Error("result does not record that the model saw the previous chapter")
	}

	get := func(path ...string) any {
		var v any = api.body
		for _, key := range path {
			m, _ := v.(map[string]any)
			v = m[key]
		}
		return v
	}
	if got := get("model"); got != "claude-opus-5-6" {
		t.Errorf("model: got %v", got)
	}
	if got := get("output_config", "effort"); got != "medium" {
		t.Errorf("effort: got %v", got)
	}
	if got := get("fallbacks"); got != "default" {
		t.Errorf("fallbacks: got %v", got)
	}
	if got := api.header.Get("anthropic-beta"); !strings.Contains(got, "server-side-fallback") {
		t.Errorf("beta header: got %q", got)
	}

	system := get("system").([]any)[0].(map[string]any)
	if system["text"] != systemPrompt || system["cache_control"] == nil {
		t.Errorf("system block is not the cached prompt: %v", system["cache_control"])
	}

	user := get("messages").([]any)[0].(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)
	for _, want := range []string{chapter.Text, `<chapter number="12">`, "The forge was cold that morning.", "Report nothing from it"} {
		if !strings.Contains(user, want) {
			t.Errorf("user message lacks %q", want)
		}
	}
	if strings.Contains(user, "An early paragraph.") {
		t.Error("user message holds more than the ending of the previous chapter")
	}

	// The schema must be strict and must list every field as required.
	eventSchema := get("output_config", "format", "schema", "properties", "events", "items").(map[string]any)
	if eventSchema["additionalProperties"] != false {
		t.Errorf("event schema allows additional properties: %v", eventSchema["additionalProperties"])
	}
	if got, want := len(eventSchema["required"].([]any)), reflect.TypeOf(novel.Event{}).NumField(); got != want {
		t.Errorf("event schema requires %d fields, want %d", got, want)
	}
	valueSchema := eventSchema["properties"].(map[string]any)["values"].(map[string]any)["items"].(map[string]any)
	if valueSchema["additionalProperties"] != false || len(valueSchema["required"].([]any)) != reflect.TypeOf(novel.Value{}).NumField() {
		t.Errorf("value schema is not strict: %v", valueSchema)
	}
	if enum := valueSchema["properties"].(map[string]any)["kind"].(map[string]any)["enum"]; !reflect.DeepEqual(enum, []any{"absolute", "change", "effect"}) {
		t.Errorf("enum of kind: got %v", enum)
	}
}

// A batch must give the results that single requests give.
func TestSubmitSendsTheRequestOfExtract(t *testing.T) {
	const previous = "The forge was cold that morning."
	single := &fakeAPI{reply: message("end_turn", novel.Output{})}
	if _, err := single.extractor(t).Extract(context.Background(), chapter, previous); err != nil {
		t.Fatal(err)
	}
	batch := &fakeAPI{reply: map[string]any{"id": "batch_1", "type": "message_batch", "processing_status": "in_progress"}}
	b, err := batch.extractor(t).Submit(context.Background(), []Input{{Chapter: chapter, Previous: previous}})
	if err != nil {
		t.Fatal(err)
	}
	if b.ID != "batch_1" || b.Prompt != PromptID() || !b.Previous || !reflect.DeepEqual(b.Chapters, []int{12}) {
		t.Errorf("batch: got %+v", b)
	}

	// The Batch API rejects requests that name a fallback.
	delete(single.body, "fallbacks")
	got := batch.body["requests"].([]any)[0].(map[string]any)["params"]
	if !reflect.DeepEqual(got, any(single.body)) {
		t.Errorf("request in the batch:\n got %v\nwant %v", got, single.body)
	}
}

func TestExtractWithoutAnAnswer(t *testing.T) {
	tests := []struct {
		name  string
		reply map[string]any
		want  string
	}{
		{"refusal", message("refusal", nil), "declined"},
		{"cut short", message("max_tokens", nil), `"max_tokens"`},
		{"schema failure", message("schema_enforcement_failed", nil), `"schema_enforcement_failed"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			api := &fakeAPI{reply: tt.reply}
			_, err := api.extractor(t).Extract(context.Background(), chapter, "")
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("got error %v, want one that mentions %s", err, tt.want)
			}
		})
	}
}

// The prompt explains the fields of the schema and the values it allows.
// This keeps the two from drifting apart.
func TestPromptNamesEveryFieldAndValue(t *testing.T) {
	enum := regexp.MustCompile(`enum=(\w+)`)
	for _, typ := range []reflect.Type{reflect.TypeOf(novel.Entity{}), reflect.TypeOf(novel.Event{}), reflect.TypeOf(novel.Value{})} {
		for i := range typ.NumField() {
			if name := typ.Field(i).Tag.Get("json"); !strings.Contains(systemPrompt, "`"+name+"`") {
				t.Errorf("prompt.md does not explain the field %q", name)
			}
			for _, m := range enum.FindAllStringSubmatch(typ.Field(i).Tag.Get("jsonschema"), -1) {
				if !strings.Contains(systemPrompt, "`"+m[1]+"`") {
					t.Errorf("prompt.md does not explain %s value %q", typ.Field(i).Name, m[1])
				}
			}
		}
	}
}

func TestEnding(t *testing.T) {
	text := "one\n\ntwo\n\nthree"
	for limit, want := range map[int]string{0: "three", 9: "three", 10: "two\n\nthree", 100: text} {
		if got := ending(text, limit); got != want {
			t.Errorf("ending(%d): got %q, want %q", limit, got, want)
		}
	}
}
