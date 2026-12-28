package main

import (
	"context"
	"flag"
	"fmt"
	"path/filepath"
	"sync"

	"github.com/anthropics/anthropic-sdk-go/v2"

	"overgeared-codex/internal/corpus"
	"overgeared-codex/internal/extract"
	"overgeared-codex/internal/jsonfile"
	"overgeared-codex/internal/novel"
)

// gap is a result that leaves lines of its chapter out.
type gap struct {
	result  novel.Extraction
	chapter corpus.Chapter
	lines   []string
}

// runFill asks the model again about the status windows and system messages
// that the result of a chapter quotes nowhere.
func runFill(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("fill", flag.ExitOnError)
	data := flags.String("data", "data", "directory that holds the chapters and the results")
	dir := flags.String("results", "", "directory of the results to fill (default DATA/extractions)")
	chapters := flags.String("chapters", "", "chapters to look at, such as 1-10 or 2,3,50-52 (default: all that have a result)")
	least := flags.Int("least", 3, "ask only about chapters with at least this many lines left out")
	model := flags.String("model", "", "model to ask (default: the one that made the result)")
	effort := flags.String("effort", "", "how much the model thinks: low, medium, high, xhigh or max (default: as for the result)")
	parallel := flags.Int("parallel", 4, "number of chapters to ask about at once")
	send := flags.Bool("send", false, "send the questions; without it the command only says what they would cost")
	flags.Parse(args)
	if *dir == "" {
		*dir = filepath.Join(*data, "extractions")
	}

	numbers, err := stored(*dir)
	if err == nil && *chapters != "" {
		numbers, err = parseChapters(*chapters)
	}
	if err != nil {
		return fmt.Errorf("fill: %w", err)
	}
	var gaps []gap
	var filled, older []int
	lines, dollars := 0, 0.0
	for _, n := range numbers {
		var g gap
		if err := jsonfile.Read(corpus.Path(*dir, n), &g.result); err != nil {
			return fmt.Errorf("fill: %w", err)
		}
		switch {
		case g.result.Filled:
			filled = append(filled, n)
			continue
		case g.result.Prompt != extract.PromptID():
			older = append(older, n)
			continue
		}
		if g.chapter, err = corpus.Load(filepath.Join(*data, "chapters"), n); err != nil {
			return fmt.Errorf("fill: chapter %d: %w", n, err)
		}
		g.lines = extract.Gaps(g.result, g.chapter.Text)
		if len(g.lines) < max(*least, 1) {
			continue
		}
		if *model != "" {
			g.result.Model = *model
		}
		if *effort != "" {
			g.result.Effort = *effort
		}
		gaps = append(gaps, g)
		lines += len(g.lines)
		// An answer takes about 80 tokens for a line, and the thinking about
		// 1,500 for a chapter.
		dollars += cost(g.result.Model, len(extract.FillQuestion(g.result, g.chapter, g.lines)), 1500+80*len(g.lines))
	}

	if len(filled) > 0 {
		fmt.Printf("filled before: chapters %s\n", ranges(filled))
	}
	if len(older) > 0 {
		fmt.Printf("left alone, because an older prompt made them: chapters %s\n", ranges(older))
	}
	if len(gaps) == 0 {
		fmt.Println("nothing to ask: no other chapter leaves out that many lines")
		return nil
	}
	var asked []int
	for _, g := range gaps {
		asked = append(asked, g.result.Chapter)
	}
	fmt.Printf("%d lines without an event in %d chapters: %s\n", lines, len(gaps), ranges(asked))
	if dollars > 0 {
		fmt.Printf("asking about them costs about $%.2f\n", dollars)
	}
	if !*send {
		fmt.Println("pass -send to ask the model")
		return nil
	}
	return fill(ctx, anthropic.NewClient(), *dir, gaps, *parallel)
}

// fill asks about the gaps and stores each result as it arrives.
func fill(ctx context.Context, client anthropic.Client, dir string, gaps []gap, parallel int) error {
	var (
		mu       sync.Mutex
		wg       sync.WaitGroup
		usage    novel.Usage
		entities int
		events   int
		failed   []int
		slots    = make(chan struct{}, max(parallel, 1))
	)
	for _, g := range gaps {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			n := g.result.Chapter
			var x novel.Extraction
			err := ctx.Err()
			if err == nil {
				var used novel.Usage
				e := extract.Extractor{Client: client, Model: g.result.Model, Effort: g.result.Effort}
				x, used, err = e.Fill(ctx, g.result, g.chapter, g.lines)
				mu.Lock()
				usage.Add(used)
				mu.Unlock()
			}
			if err == nil {
				err = jsonfile.Write(corpus.Path(dir, n), x)
			}
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				failed = append(failed, n)
				fmt.Printf("chapter %d: failed: %v\n", n, err)
				return
			}
			newEntities, newEvents := len(x.Entities)-len(g.result.Entities), len(x.Events)-len(g.result.Events)
			entities, events = entities+newEntities, events+newEvents
			fmt.Printf("chapter %d: %d more entities, %d more events\n", n, newEntities, newEvents)
		})
	}
	wg.Wait()
	fmt.Printf("added %d entities and %d events to %s\n", entities, events, dir)
	fmt.Printf("tokens: %d input, %d cache write, %d cache read, %d output\n", usage.Input, usage.CacheWrite, usage.CacheRead, usage.Output)
	if len(failed) > 0 {
		return fmt.Errorf("fill: %d chapters failed: %s. Run the command again to retry them", len(failed), ranges(failed))
	}
	return nil
}
