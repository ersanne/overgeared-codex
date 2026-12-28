package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"overgeared-codex/internal/corpus"
	"overgeared-codex/internal/jsonfile"
	"overgeared-codex/internal/novel"
)

func TestFillKeepsWhatFailed(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		stop := "end_turn"
		if calls == 2 {
			stop = "max_tokens"
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(succeeded(stop).(map[string]any)["message"])
	}))
	defer srv.Close()
	client := anthropic.NewClient(option.WithBaseURL(srv.URL), option.WithAPIKey("test"), option.WithMaxRetries(0))
	dir := filepath.Join(t.TempDir(), "run")
	var gaps []gap
	for _, n := range []int{3, 5} {
		gaps = append(gaps, gap{result: novel.Extraction{Chapter: n, Model: "a-model"}, chapter: corpus.Chapter{Number: n, Text: "[Maren gained 2.]"}, lines: []string{"[Maren gained 2.]"}})
	}
	if err := fill(t.Context(), client, dir, gaps, 1); err == nil {
		t.Error("got no error for the chapter that failed")
	}
	numbers, err := stored(dir)
	if err != nil || len(numbers) != 1 {
		t.Fatalf("stored %v, %v; want one chapter", numbers, err)
	}
	var x novel.Extraction
	if err := jsonfile.Read(corpus.Path(dir, numbers[0]), &x); err != nil || !x.Filled || len(x.Entities) != 1 {
		t.Errorf("got %+v, %v; want the filled result", x, err)
	}
}
