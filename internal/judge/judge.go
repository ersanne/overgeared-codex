// Package judge asks a model which names belong to the same entity.
package judge

import (
	"context"

	"overgeared-codex/internal/claude"
	"overgeared-codex/internal/names"
	"overgeared-codex/internal/novel"
)

// Ask asks the model about the pairs of q, which the book wrote.
func Ask(ctx context.Context, b *names.Book, m claude.Model, q names.Question) ([]names.Decision, novel.Usage, error) {
	var out names.Answers
	msg, err := m.Ask(ctx, names.JudgePrompt, q.Text, &out)
	if err != nil {
		return nil, novel.Usage{}, err
	}
	usage := novel.Usage{Input: msg.Usage.InputTokens, CacheWrite: msg.Usage.CacheCreationInputTokens,
		CacheRead: msg.Usage.CacheReadInputTokens, Output: msg.Usage.OutputTokens}
	decisions, err := b.Answered(q, out, string(msg.Model))
	return decisions, usage, err
}
