// Package extract asks a model for the entities and events of one chapter
// and checks the answer against the chapter text.
package extract

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"

	"overgeared-codex/internal/claude"
	"overgeared-codex/internal/corpus"
	"overgeared-codex/internal/novel"
)

//go:embed prompt.md
var systemPrompt string

// How much of the previous chapter the model sees.
const previousChars = 1500

// Extractor extracts chapters with one model.
type Extractor struct {
	Client anthropic.Client
	Model  string
	Effort string
}

// Extract returns the checked entities and events of ch. If previous, the
// text of the chapter before it, is not empty, the model sees its ending.
func (e Extractor) Extract(ctx context.Context, ch corpus.Chapter, previous string) (novel.Extraction, error) {
	var out novel.Output
	msg, err := e.model().Ask(ctx, systemPrompt, userPrompt(ch, previous), &out)
	if err != nil {
		return novel.Extraction{}, err
	}
	x := extraction(Input{Chapter: ch, Previous: previous}, msg, out)
	x.Effort, x.Prompt = e.Effort, PromptID()
	return x, nil
}

func (e Extractor) model() claude.Model {
	return claude.Model{Client: e.Client, Name: e.Model, Effort: e.Effort}
}

// extraction checks the answer against the chapter.
func extraction(in Input, msg *anthropic.BetaMessage, out novel.Output) novel.Extraction {
	entities, events := check(out, in.Chapter.Text)
	return novel.Extraction{
		Chapter:  in.Chapter.Number,
		Model:    string(msg.Model),
		Previous: in.Previous != "",
		Usage:    usageOf(msg),
		Entities: entities,
		Events:   events,
	}
}

func usageOf(msg *anthropic.BetaMessage) novel.Usage {
	return novel.Usage{
		Input:      msg.Usage.InputTokens,
		CacheWrite: msg.Usage.CacheCreationInputTokens,
		CacheRead:  msg.Usage.CacheReadInputTokens,
		Output:     msg.Usage.OutputTokens,
	}
}

func userPrompt(ch corpus.Chapter, previous string) string {
	var b strings.Builder
	if previous != "" {
		fmt.Fprintf(&b, "<previous_chapter_ending>\n%s\n</previous_chapter_ending>\n\n", ending(previous, previousChars))
		b.WriteString("The ending of the previous chapter is there only so that you can tell who \"he\" or \"she\" is when the chapter opens mid-scene. Report nothing from it, and take no names from it.\n\n")
	}
	fmt.Fprintf(&b, "<chapter number=\"%d\">\n%s\n</chapter>\n\n", ch.Number, ch.Text)
	fmt.Fprintf(&b, "Report the entities and events of chapter %d.", ch.Number)
	return b.String()
}

// ending returns the last paragraphs of text that fit into limit bytes, and
// at least the last one.
func ending(text string, limit int) string {
	paragraphs := strings.Split(text, "\n\n")
	start := len(paragraphs) - 1
	size := len(paragraphs[start])
	for start > 0 && size+len(paragraphs[start-1])+2 <= limit {
		start--
		size += len(paragraphs[start]) + 2
	}
	return strings.Join(paragraphs[start:], "\n\n")
}

// PromptID is a short fingerprint of the system prompt. Results made with
// another prompt carry another ID.
func PromptID() string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(systemPrompt)))[:12]
}
