package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"

	"overgeared-codex/internal/corpus"
	"overgeared-codex/internal/extract"
	"overgeared-codex/internal/jsonfile"
	"overgeared-codex/internal/novel"
)

// extraction extracts chapters into a directory and keeps count.
type extraction struct {
	extractor extract.Extractor
	// chapters and out are the directories of the chapters and the results.
	chapters, out string
	// previous also shows the model the ending of the chapter before.
	previous bool
	// force replaces results that exist.
	force bool

	mu     sync.Mutex
	usage  novel.Usage
	done   int
	failed []int
}

// now extracts the chapters with one request each, parallel at a time.
func (x *extraction) now(ctx context.Context, numbers []int, parallel int) error {
	if _, err := os.Stat(x.batchFile()); err == nil {
		return fmt.Errorf("%s names a batch whose results were not collected: pass -batch to collect them first", x.batchFile())
	}
	var wg sync.WaitGroup
	slots := make(chan struct{}, max(parallel, 1))
	for _, n := range x.wanted(numbers) {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()

			if ctx.Err() != nil {
				x.fail(n, ctx.Err())
				return
			}
			in, err := x.load(n, x.previous)
			if err != nil {
				x.fail(n, err)
				return
			}
			got, err := x.extractor.Extract(ctx, in.Chapter, in.Previous)
			if err == nil {
				err = x.store(got)
			}
			if err != nil {
				x.fail(n, err)
			}
		})
	}
	wg.Wait()
	return x.summary("Run the command again to retry them")
}

// batch extracts the chapters with the Batch API and asks every interval
// whether it is done. A file in the results directory names the batch until
// its results are stored, so that an interrupted command can be run again
// without paying twice.
func (x *extraction) batch(ctx context.Context, numbers []int, interval time.Duration) error {
	var open extract.Batch
	switch err := jsonfile.Read(x.batchFile(), &open); {
	case err == nil:
		fmt.Printf("found the batch of chapters %s, sent to %s at %s\n", ranges(open.Chapters), open.Model, open.Created.Local().Format("2006-01-02 15:04"))
		if err := x.collect(ctx, open, interval); err != nil {
			return err
		}
		// Chapters of this batch that failed wait for the next command, so
		// that one that always fails is not paid for in a loop.
		numbers = slices.DeleteFunc(numbers, func(n int) bool { return slices.Contains(open.Chapters, n) })
	case !errors.Is(err, fs.ErrNotExist):
		return err
	}

	var inputs []extract.Input
	for _, n := range x.wanted(numbers) {
		in, err := x.load(n, x.previous)
		if err != nil {
			x.fail(n, err)
			continue
		}
		inputs = append(inputs, in)
	}
	if len(inputs) > 0 {
		// Creating the directory first keeps a batch from being paid for
		// that cannot be noted down.
		if err := os.MkdirAll(x.out, 0o755); err != nil {
			return err
		}
		b, err := x.extractor.Submit(ctx, inputs)
		if err != nil {
			return fmt.Errorf("send the batch: %w", err)
		}
		if err := jsonfile.Write(x.batchFile(), b); err != nil {
			return fmt.Errorf("batch %s is on its way, but was not noted down: %w", b.ID, err)
		}
		fmt.Printf("sent chapters %s as batch %s\n", ranges(b.Chapters), b.ID)
		if err := x.collect(ctx, b, interval); err != nil {
			return err
		}
	}
	return x.summary("Run the command again to retry them, or without -batch if the model declined them: another model then takes over")
}

// collect waits for the batch and stores its results.
func (x *extraction) collect(ctx context.Context, b extract.Batch, interval time.Duration) error {
	fmt.Println("waiting for the results: most batches take less than an hour, some up to 24. You can stop with Ctrl-C and run the same command later.")
	if err := x.wait(ctx, b, interval); err != nil {
		return err
	}
	load := func(n int) (extract.Input, error) { return x.load(n, b.Previous) }
	err := x.extractor.Collect(ctx, b, load, func(n int, got novel.Extraction, err error) error {
		if err != nil {
			x.fail(n, err)
			return nil
		}
		return x.store(got)
	})
	if err != nil {
		return fmt.Errorf("collect batch %s, run the command again to retry: %w", b.ID, err)
	}
	return os.Remove(x.batchFile())
}

// wait returns once the batch has ended. A lost connection does not stop it.
func (x *extraction) wait(ctx context.Context, b extract.Batch, interval time.Duration) error {
	lost := false
	for {
		ended, err := x.extractor.Ended(ctx, b)
		switch {
		case ctx.Err() != nil:
			return fmt.Errorf("stopped waiting. Batch %s goes on, run the same command again to collect it", b.ID)
		case err != nil && !passing(err):
			return fmt.Errorf("batch %s (delete %s to give it up): %w", b.ID, x.batchFile(), err)
		case err != nil && !lost:
			fmt.Printf("cannot reach the API, still trying: %v\n", err)
		case ended:
			return nil
		}
		lost = err != nil
		select {
		case <-ctx.Done():
		case <-time.After(interval):
		}
	}
}

// passing reports whether the same request can succeed later.
func passing(err error) bool {
	var api *anthropic.Error
	if !errors.As(err, &api) {
		return true
	}
	return api.StatusCode >= 500 || api.StatusCode == http.StatusTooManyRequests || api.StatusCode == http.StatusRequestTimeout
}

func (x *extraction) batchFile() string {
	return filepath.Join(x.out, "batch.json")
}

// wanted returns the chapters that still need a result.
func (x *extraction) wanted(numbers []int) []int {
	var wanted []int
	for _, n := range numbers {
		var old novel.Extraction
		switch err := jsonfile.Read(corpus.Path(x.out, n), &old); {
		case err != nil || x.force:
			wanted = append(wanted, n)
		case old.Prompt == extract.PromptID():
			fmt.Printf("chapter %d: already extracted\n", n)
		default:
			fmt.Printf("chapter %d: kept the result of an older prompt, pass -force to replace it\n", n)
		}
	}
	return wanted
}

func (x *extraction) load(n int, withPrevious bool) (extract.Input, error) {
	ch, err := corpus.Load(x.chapters, n)
	if errors.Is(err, fs.ErrNotExist) {
		return extract.Input{}, fmt.Errorf("not imported: %s is missing", corpus.Path(x.chapters, n))
	}
	if err != nil {
		return extract.Input{}, err
	}
	in := extract.Input{Chapter: ch}
	if withPrevious {
		// A chapter can lack a predecessor, as the first one does.
		previous, _ := corpus.Load(x.chapters, n-1)
		in.Previous = previous.Text
	}
	return in, nil
}

func (x *extraction) store(got novel.Extraction) error {
	if err := jsonfile.Write(corpus.Path(x.out, got.Chapter), got); err != nil {
		return err
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	x.done++
	x.usage.Add(got.Usage)
	fmt.Printf("chapter %d: %d entities, %d events, %d flagged\n", got.Chapter, len(got.Entities), len(got.Events), got.Flagged())
	return nil
}

func (x *extraction) fail(n int, err error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.failed = append(x.failed, n)
	fmt.Printf("chapter %d: failed: %v\n", n, err)
}

// summary prints what was extracted. If chapters failed, it returns an error
// that ends with the advice.
func (x *extraction) summary(advice string) error {
	fmt.Printf("extracted %d chapters into %s\n", x.done, x.out)
	fmt.Printf("tokens: %d input, %d cache write, %d cache read, %d output\n",
		x.usage.Input, x.usage.CacheWrite, x.usage.CacheRead, x.usage.Output)
	if len(x.failed) > 0 {
		return fmt.Errorf("%d chapters failed: %s. %s", len(x.failed), ranges(x.failed), advice)
	}
	return nil
}
