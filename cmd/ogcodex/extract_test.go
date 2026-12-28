package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"overgeared-codex/internal/corpus"
	"overgeared-codex/internal/extract"
	"overgeared-codex/internal/jsonfile"
	"overgeared-codex/internal/novel"
)

// fakeBatches is a Batch API that knows one kind of answer: the result each
// chapter gets.
type fakeBatches struct {
	// results maps a custom ID to its result. The default is a success.
	results map[string]any
	// polls is called on every question for the status, and returns the
	// HTTP status and whether the batch has ended.
	polls func(count int) (int, bool)
	// create is the HTTP status of the answer to a new batch.
	create int

	sent  [][]string
	asked int
}

func succeeded(stopReason string) any {
	content := []any{}
	if stopReason == "end_turn" {
		text, _ := json.Marshal(novel.Output{Entities: []novel.Entity{{Name: "Maren", Named: true, Kind: "character"}}})
		content = append(content, map[string]any{"type": "text", "text": string(text)})
	}
	return map[string]any{"type": "succeeded", "message": map[string]any{
		"id": "msg_1", "type": "message", "role": "assistant", "model": "claude-opus-5-6",
		"content": content, "stop_reason": stopReason, "usage": map[string]any{"input_tokens": 10, "output_tokens": 5},
	}}
}

func (f *fakeBatches) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	batch := map[string]any{"id": "batch_1", "type": "message_batch", "processing_status": "in_progress", "created_at": "2026-01-02T03:04:05Z"}
	switch {
	case r.Method == http.MethodPost:
		var body struct {
			Requests []struct {
				CustomID string `json:"custom_id"`
			}
		}
		json.NewDecoder(r.Body).Decode(&body)
		var ids []string
		for _, req := range body.Requests {
			ids = append(ids, req.CustomID)
		}
		f.sent = append(f.sent, ids)
		if f.create != 0 {
			w.WriteHeader(f.create)
		}
		json.NewEncoder(w).Encode(batch)
	case strings.HasSuffix(r.URL.Path, "/results"):
		// The API returns results in any order.
		for _, id := range slices.Backward(f.sent[len(f.sent)-1]) {
			result, ok := f.results[id]
			if !ok {
				result = succeeded("end_turn")
			}
			if result != nil {
				json.NewEncoder(w).Encode(map[string]any{"custom_id": id, "result": result})
			}
		}
	default:
		f.asked++
		status, ended := http.StatusOK, true
		if f.polls != nil {
			status, ended = f.polls(f.asked)
		}
		if ended {
			batch["processing_status"] = "ended"
		}
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(batch)
	}
}

// newExtraction returns an extraction of a corpus with chapters 1 to 6.
func newExtraction(t *testing.T, api *fakeBatches, opts ...option.RequestOption) func() *extraction {
	t.Helper()
	srv := httptest.NewServer(api)
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	for n := 1; n <= 6; n++ {
		if err := corpus.Save(filepath.Join(dir, "chapters"), corpus.Chapter{Number: n, Text: "Maren lifted the hammer."}); err != nil {
			t.Fatal(err)
		}
	}
	opts = append([]option.RequestOption{option.WithBaseURL(srv.URL), option.WithAPIKey("test"), option.WithMaxRetries(0)}, opts...)
	// Every command starts with a new extraction.
	return func() *extraction {
		return &extraction{
			extractor: extract.Extractor{Client: anthropic.NewClient(opts...), Model: "claude-opus-5-6", Effort: "medium"},
			chapters:  filepath.Join(dir, "chapters"),
			out:       filepath.Join(dir, "out"),
		}
	}
}

// results returns the chapters that have a result.
func results(t *testing.T, x *extraction) []int {
	t.Helper()
	var numbers []int
	for n := range 10 {
		var got novel.Extraction
		if err := jsonfile.Read(corpus.Path(x.out, n), &got); err != nil {
			continue
		}
		if got.Chapter != n || got.Prompt != extract.PromptID() || got.Effort != "medium" || got.Usage.Output != 5 || len(got.Entities) != 1 {
			t.Errorf("result of chapter %d: %+v", n, got)
		}
		numbers = append(numbers, n)
	}
	return numbers
}

func TestBatchStoresResultsAndNamesFailures(t *testing.T) {
	api := &fakeBatches{
		results: map[string]any{
			"chapter-2": succeeded("refusal"),
			"chapter-3": map[string]any{"type": "expired"},
			"chapter-4": map[string]any{"type": "errored", "error": map[string]any{
				"type": "error", "error": map[string]any{"type": "invalid_request_error", "message": "too long"}}},
			"chapter-5": nil,
		},
		polls: func(count int) (int, bool) {
			// The connection fails for a while.
			if count == 2 {
				return http.StatusBadGateway, false
			}
			return http.StatusOK, count >= 4
		},
	}
	command := newExtraction(t, api)
	x := command()

	err := x.batch(context.Background(), []int{1, 2, 3, 4, 5, 6, 7}, time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "5 chapters failed: 2-5, 7") {
		t.Errorf("got error %v, want one that names chapters 2-5 and 7", err)
	}
	if got := results(t, x); !reflect.DeepEqual(got, []int{1, 6}) {
		t.Errorf("stored %v, want chapters 1 and 6", got)
	}
	if api.asked != 4 {
		t.Errorf("asked %d times for the status, want 4", api.asked)
	}
	if _, err := os.Stat(x.batchFile()); err == nil {
		t.Error("the batch file is still there after the results were stored")
	}

	// The next command sends only the chapters without a result.
	api.results = nil
	if err := command().batch(context.Background(), []int{1, 2, 3, 4, 5, 6}, time.Millisecond); err != nil {
		t.Fatal(err)
	}
	want := []string{"chapter-2", "chapter-3", "chapter-4", "chapter-5"}
	if len(api.sent) != 2 || !reflect.DeepEqual(api.sent[1], want) {
		t.Errorf("sent %v, want a second batch with %v", api.sent, want)
	}
}

func TestBatchGoesOnAfterAnInterruption(t *testing.T) {
	ctx, interrupt := context.WithCancel(context.Background())
	api := &fakeBatches{
		results: map[string]any{"chapter-2": succeeded("refusal")},
		polls: func(count int) (int, bool) {
			if count == 1 {
				interrupt()
				return http.StatusOK, false
			}
			return http.StatusOK, true
		},
	}
	command := newExtraction(t, api)

	err := command().batch(ctx, []int{1, 2}, time.Hour)
	if err == nil || !strings.Contains(err.Error(), "batch_1") {
		t.Errorf("got error %v, want one that names the batch", err)
	}
	if err := command().now(context.Background(), []int{1, 2}, 1); err == nil || !strings.Contains(err.Error(), "-batch") {
		t.Errorf("single requests while a batch is open: got error %v, want one that points to -batch", err)
	}
	if len(api.sent) != 1 {
		t.Fatalf("sent %v, want one batch", api.sent)
	}

	// The same command, with a chapter added, collects the batch and sends
	// only the new chapter. The one that failed is not sent again.
	x := command()
	err = x.batch(context.Background(), []int{1, 2, 3}, time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "1 chapters failed: 2.") {
		t.Errorf("got error %v, want one that names chapter 2", err)
	}
	if want := [][]string{{"chapter-1", "chapter-2"}, {"chapter-3"}}; !reflect.DeepEqual(api.sent, want) {
		t.Errorf("sent %v, want %v", api.sent, want)
	}
	if got := results(t, x); !reflect.DeepEqual(got, []int{1, 3}) {
		t.Errorf("stored %v, want chapters 1 and 3", got)
	}
}

func TestBatchIsNotSentTwice(t *testing.T) {
	api := &fakeBatches{create: http.StatusInternalServerError}
	// The SDK repeats failed requests unless told otherwise.
	x := newExtraction(t, api, option.WithMaxRetries(3))()
	err := x.batch(context.Background(), []int{1}, time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "may exist all the same") {
		t.Errorf("got error %v, want a warning that the batch may exist", err)
	}
	if len(api.sent) != 1 {
		t.Errorf("sent the batch %d times, want once", len(api.sent))
	}
}

func TestBatchThatIsGone(t *testing.T) {
	api := &fakeBatches{polls: func(int) (int, bool) { return http.StatusNotFound, false }}
	x := newExtraction(t, api)()
	err := x.batch(context.Background(), []int{1}, time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("delete %s", x.batchFile())) {
		t.Errorf("got error %v, want one that says how to give the batch up", err)
	}
}
