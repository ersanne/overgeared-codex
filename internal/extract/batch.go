package extract

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"overgeared-codex/internal/claude"
	"overgeared-codex/internal/corpus"
	"overgeared-codex/internal/novel"
)

// Batch is a set of chapters handed to the Batch API, which works through
// them in its own time at half the price. The API keeps the results for 29
// days, so a Batch stored in a file can be collected later.
type Batch struct {
	ID      string    `json:"id"`
	Created time.Time `json:"created"`
	Model   string    `json:"model"`
	Effort  string    `json:"effort"`
	Prompt  string    `json:"prompt"`
	// Previous says that the model was to see the ending of the chapter
	// before each one.
	Previous bool  `json:"previous"`
	Chapters []int `json:"chapters"`
}

// Input is a chapter to extract, with the text of the chapter before it if
// the model is to see its ending.
type Input struct {
	Chapter  corpus.Chapter
	Previous string
}

// Submit hands the chapters to the Batch API as one batch.
//
// Unlike Extract, a batch cannot turn to another model when the model
// declines a chapter.
func (e Extractor) Submit(ctx context.Context, inputs []Input) (Batch, error) {
	b := Batch{Model: e.Model, Effort: e.Effort, Prompt: PromptID()}
	var requests []anthropic.BetaMessageBatchNewParamsRequest
	for _, in := range inputs {
		b.Chapters = append(b.Chapters, in.Chapter.Number)
		b.Previous = b.Previous || in.Previous != ""
		requests = append(requests, anthropic.BetaMessageBatchNewParamsRequest{
			CustomID: customID(in.Chapter.Number),
			Params: anthropic.BetaMessageBatchNewParamsRequestParams{
				Model:        anthropic.Model(e.Model),
				MaxTokens:    claude.MaxTokens,
				System:       claude.System(systemPrompt),
				Messages:     claude.Question(userPrompt(in.Chapter, in.Previous)),
				OutputConfig: e.model().Output(new(novel.Output)),
			},
		})
	}
	// A request that is repeated after its answer got lost would create,
	// and bill, a second batch.
	created, err := e.Client.Beta.Messages.Batches.New(ctx,
		anthropic.BetaMessageBatchNewParams{Requests: requests}, option.WithMaxRetries(0))
	if err != nil {
		var refused *anthropic.Error
		if !errors.As(err, &refused) || refused.StatusCode >= 500 {
			err = fmt.Errorf("%w (the batch may exist all the same: look for it in the Claude Console before you send it again)", err)
		}
		return Batch{}, err
	}
	b.ID, b.Created = created.ID, created.CreatedAt
	return b, nil
}

// Ended reports whether the API is done with the batch.
func (e Extractor) Ended(ctx context.Context, b Batch) (bool, error) {
	got, err := e.Client.Beta.Messages.Batches.Get(ctx, b.ID, anthropic.BetaMessageBatchGetParams{},
		option.WithRequestTimeout(time.Minute))
	if err != nil {
		return false, err
	}
	return got.ProcessingStatus == anthropic.BetaMessageBatchProcessingStatusEnded, nil
}

// Collect calls each with the checked result of every chapter of an ended
// batch, or with the reason why the chapter has none. It looks chapters up
// with load. It stops at the first error that each returns.
func (e Extractor) Collect(ctx context.Context, b Batch, load func(n int) (Input, error), each func(n int, x novel.Extraction, err error) error) error {
	numbers := map[string]int{}
	for _, n := range b.Chapters {
		numbers[customID(n)] = n
	}
	results := e.Client.Beta.Messages.Batches.ResultsStreaming(ctx, b.ID, anthropic.BetaMessageBatchResultsParams{})
	defer results.Close()
	for results.Next() {
		result := results.Current()
		n, ok := numbers[result.CustomID]
		if !ok {
			continue
		}
		delete(numbers, result.CustomID)
		x, err := b.extraction(n, result.Result, load)
		if err := each(n, x, err); err != nil {
			return err
		}
	}
	if err := results.Err(); err != nil {
		return err
	}
	for _, n := range b.Chapters {
		if _, missing := numbers[customID(n)]; missing {
			if err := each(n, novel.Extraction{}, errors.New("the batch holds no result for it")); err != nil {
				return err
			}
		}
	}
	return nil
}

func (b Batch) extraction(n int, result anthropic.BetaMessageBatchResultUnion, load func(n int) (Input, error)) (novel.Extraction, error) {
	switch r := result.AsAny().(type) {
	case anthropic.BetaMessageBatchSucceededResult:
		if err := claude.StopError(&r.Message); err != nil {
			return novel.Extraction{}, err
		}
		out, err := answer(&r.Message)
		if err != nil {
			return novel.Extraction{}, err
		}
		in, err := load(n)
		if err != nil {
			return novel.Extraction{}, err
		}
		x := extraction(in, &r.Message, out)
		x.Effort, x.Prompt = b.Effort, b.Prompt
		return x, nil
	case anthropic.BetaMessageBatchErroredResult:
		return novel.Extraction{}, fmt.Errorf("%s: %s", r.Error.Error.Type, r.Error.Error.Message)
	case anthropic.BetaMessageBatchExpiredResult:
		return novel.Extraction{}, errors.New("the batch ran out of time before it got to this chapter")
	case anthropic.BetaMessageBatchCanceledResult:
		return novel.Extraction{}, errors.New("the batch was canceled")
	}
	return novel.Extraction{}, fmt.Errorf("unknown kind of result %q", result.Type)
}

// answer parses the model's answer. The SDK does so only for single requests.
func answer(msg *anthropic.BetaMessage) (novel.Output, error) {
	var out novel.Output
	for _, block := range msg.Content {
		if block.Type == "text" {
			if err := json.Unmarshal([]byte(block.Text), &out); err != nil {
				return novel.Output{}, fmt.Errorf("the answer does not parse: %w", err)
			}
			return out, nil
		}
	}
	return novel.Output{}, errors.New("the message holds no answer")
}

func customID(n int) string {
	return fmt.Sprintf("chapter-%d", n)
}
