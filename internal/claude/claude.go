// Package claude asks a model one question and gets an answer of a given
// form.
package claude

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

const (
	// MaxTokens leaves room for the answer and the model's thinking, which
	// counts against the same limit.
	MaxTokens = 32000
	// The SDK asks for streaming above about 21,000 tokens unless the
	// request names its timeout.
	requestTimeout = 20 * time.Minute
)

// Model is a model with the effort it puts into an answer.
type Model struct {
	Client anthropic.Client
	Name   string
	Effort string
}

// Ask sends one question and parses the answer into out, a pointer to a
// struct that defines the form of the answer.
func (m Model) Ask(ctx context.Context, system, question string, out any) (*anthropic.BetaMessage, error) {
	msg, err := m.Client.Beta.Messages.New(ctx, anthropic.BetaMessageNewParams{
		Model:        anthropic.Model(m.Name),
		MaxTokens:    MaxTokens,
		System:       System(system),
		Messages:     Question(question),
		OutputConfig: m.Output(out),
		// If the model declines a question, the API retries it on the model
		// Anthropic recommends as a substitute.
		Betas:     []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01},
		Fallbacks: anthropic.BetaFallbacksParamOfDefault(),
	}, option.WithRequestTimeout(requestTimeout))
	// A parse error comes with the message, whose stop reason explains it.
	if err != nil && !errors.Is(err, anthropic.ErrStructuredOutputParse) {
		return nil, err
	}
	if err := StopError(msg); err != nil {
		return nil, err
	}
	return msg, err
}

// System returns the instructions. They are the same for many questions, so
// they are cached.
func System(text string) []anthropic.BetaTextBlockParam {
	return []anthropic.BetaTextBlockParam{{
		Text:         text,
		CacheControl: anthropic.NewBetaCacheControlEphemeralParam(),
	}}
}

// Question returns a conversation that holds one question.
func Question(text string) []anthropic.BetaMessageParam {
	return []anthropic.BetaMessageParam{anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(text))}
}

// Output asks for an answer in the form of out. The SDK derives the schema
// from it.
func (m Model) Output(out any) anthropic.BetaOutputConfigParam {
	return anthropic.BetaOutputConfigParam{
		Effort: anthropic.BetaOutputConfigEffort(m.Effort),
		Format: anthropic.BetaJSONOutputFormatParam{Schema: out},
	}
}

// StopError explains why the model stopped before it finished its answer.
func StopError(msg *anthropic.BetaMessage) error {
	switch msg.StopReason {
	case anthropic.BetaStopReasonEndTurn:
		return nil
	case anthropic.BetaStopReasonRefusal:
		return fmt.Errorf("the model declined (category %q)", msg.StopDetails.Category)
	}
	return fmt.Errorf("the model stopped with %q before finishing its answer", msg.StopReason)
}
