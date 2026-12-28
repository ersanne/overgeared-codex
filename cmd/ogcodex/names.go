package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/anthropics/anthropic-sdk-go/v2"

	"overgeared-codex/internal/claude"
	"overgeared-codex/internal/judge"
	"overgeared-codex/internal/library"
	"overgeared-codex/internal/names"
	"overgeared-codex/internal/novel"
	"overgeared-codex/internal/store"
)

// Dollars for a million tokens of input and output.
var prices = map[string][2]float64{
	"claude-haiku-5-5":  {0.10, 0.50},
	"claude-sonnet-5-6": {2, 10},
	"claude-opus-5-6":   {4, 20},
}

// runBuild loads the results of all chapters into the database.
func runBuild(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("build", flag.ExitOnError)
	data := flags.String("data", "data", "directory that holds the results")
	results := flags.String("results", "", "directory of the results to load (default DATA/extractions)")
	fixes := flags.String("corrections", "", "directory of the corrections (default DATA/corrections)")
	db := flags.String("db", "", "database to write (default DATA/codex.db)")
	flags.Parse(args)
	origin := store.Origin{
		Results:     cmp.Or(*results, filepath.Join(*data, "extractions")),
		Corrections: cmp.Or(*fixes, filepath.Join(*data, "corrections")),
	}

	numbers, err := stored(origin.Results)
	if err != nil {
		return fmt.Errorf("build: %w", err)
	}
	if len(numbers) == 0 {
		return fmt.Errorf("build: %s holds no results", origin.Results)
	}
	s, err := store.Create(ctx, dbPath(*db, *data))
	if err != nil {
		return fmt.Errorf("build: %w", err)
	}
	defer s.Close()
	all, built, err := library.Build(ctx, s, origin, numbers)
	if err != nil {
		return fmt.Errorf("build: %w", err)
	}
	prompts := map[string]bool{}
	for _, x := range all {
		prompts[x.Prompt] = true
	}
	book, err := s.Book(ctx, store.AllChapters)
	if err != nil {
		return fmt.Errorf("build: %w", err)
	}

	fmt.Printf("loaded chapters %s into %s\n", ranges(numbers), dbPath(*db, *data))
	if missing := gaps(numbers); len(missing) > 0 {
		fmt.Printf("missing: %s\n", ranges(missing))
	}
	if len(prompts) > 1 {
		fmt.Printf("the results come from %d different prompts\n", len(prompts))
	}
	if built.Applied+built.Settled > 0 {
		fmt.Printf("corrections: %d applied, %d that the results have made superfluous\n", built.Applied, built.Settled)
	}
	if len(built.Stale) > 0 {
		fmt.Printf("corrections that fit nothing any more in chapters %s: see the page of corrections of companion -edit\n", ranges(built.Stale))
	}
	if built.Exported {
		fmt.Printf("wrote the decisions about names from the database into %s, which counts from now on\n", origin.Corrections)
	}
	entities, conflicts := book.Entities(numbers[len(numbers)-1])
	fmt.Printf("%d entities, %d pairs of names to resolve\n", len(entities), len(book.Candidates()))
	if open := book.Unsettled(); len(open) > 0 {
		fmt.Printf("not settled: who tells chapters %s. Say so with: ogcodex narrator -chapters LIST NAME\n", ranges(open))
	}
	printConflicts(os.Stdout, conflicts)
	return nil
}

// runResolve asks a model which names belong to the same entity.
func runResolve(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("resolve", flag.ExitOnError)
	data := flags.String("data", "data", "directory that holds the database")
	db := flags.String("db", "", "database to use (default DATA/codex.db)")
	model := flags.String("model", "claude-sonnet-5-6", "model to ask")
	effort := flags.String("effort", "medium", "how much the model thinks: low, medium, high, xhigh or max")
	send := flags.Bool("send", false, "send the questions; without it the command only says what they would cost")
	flags.Parse(args)

	s, err := openStore(ctx, *db, *data)
	if err != nil {
		return fmt.Errorf("resolve: %w", err)
	}
	defer s.Close()
	book, err := s.Book(ctx, store.AllChapters)
	if err != nil {
		return fmt.Errorf("resolve: %w", err)
	}
	candidates := book.Candidates()
	questions := book.Questions(candidates)
	if len(questions) == 0 {
		fmt.Println("nothing to ask: every pair of names is decided")
		return nil
	}
	fmt.Printf("%d pairs of names in %d requests to %s%s\n", len(candidates), len(questions), *model, estimate(*model, candidates, questions))
	if !*send {
		fmt.Println("pass -send to ask the model")
		return nil
	}
	return resolve(ctx, s, book, claude.Model{Client: anthropic.NewClient(), Name: *model, Effort: *effort}, questions)
}

// resolve asks the questions and stores each answer as it arrives, so that
// an interrupted command keeps what was paid for.
func resolve(ctx context.Context, s *library.Library, book *names.Book, model claude.Model, questions []names.Question) error {
	var (
		mu     sync.Mutex
		wg     sync.WaitGroup
		usage  novel.Usage
		failed []error
		tally  = map[names.Verdict]int{}
		slots  = make(chan struct{}, 4)
	)
	for _, q := range questions {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			if ctx.Err() != nil {
				return
			}
			decisions, used, err := judge.Ask(ctx, book, model, q)

			mu.Lock()
			defer mu.Unlock()
			usage.Add(used)
			if err == nil {
				err = s.Decide(context.WithoutCancel(ctx), decisions...)
			}
			if err != nil {
				failed = append(failed, err)
				return
			}
			for _, d := range decisions {
				tally[d.Verdict]++
			}
		})
	}
	wg.Wait()

	fmt.Printf("%d same, %d different, %d unsure and kept apart\n", tally[names.Same], tally[names.Different], tally[names.Unsure])
	fmt.Printf("tokens: %d input, %d cache write, %d cache read, %d output\n", usage.Input, usage.CacheWrite, usage.CacheRead, usage.Output)
	if ctx.Err() != nil {
		return errors.New("resolve: stopped. Run the command again to ask the rest")
	}
	if len(failed) > 0 {
		return fmt.Errorf("resolve: %d of %d requests failed, run the command again to repeat them. The first error: %w", len(failed), len(questions), failed[0])
	}
	book, err := s.Book(ctx, store.AllChapters)
	if err != nil {
		return fmt.Errorf("resolve: %w", err)
	}
	if left := len(book.Candidates()); left > 0 {
		fmt.Printf("%d pairs of names are left to resolve\n", left)
	}
	return nil
}

// estimate says what the questions cost, roughly.
func estimate(model string, candidates []names.Candidate, questions []names.Question) string {
	chars := 0
	for _, q := range questions {
		chars += q.Size()
	}
	// The answer takes about 100 tokens a pair, and the thinking about as
	// much again.
	dollars := cost(model, chars, 200*len(candidates))
	if dollars == 0 {
		return ""
	}
	return fmt.Sprintf(", about $%.2f", dollars)
}

// cost returns roughly what a question of so many characters and an answer of
// so many tokens cost in dollars, or 0 for a model without a known price.
func cost(model string, chars, output int) float64 {
	price := prices[model]
	// A token holds about 2.8 characters of this text.
	return (float64(chars)/2.8*price[0] + float64(output)*price[1]) / 1e6
}

// runNames lists the entities as a reader of a chapter knows them.
func runNames(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("names", flag.ExitOnError)
	data := flags.String("data", "data", "directory that holds the database")
	db := flags.String("db", "", "database to use (default DATA/codex.db)")
	upto := flags.Int("upto", 0, "the last chapter you have read: nothing later is shown (required)")
	kind := flags.String("kind", "", "show only this kind, such as character, item, skill, place or faction")
	unsure := flags.Bool("unsure", false, "show the pairs of names that the model could not settle")
	flags.Parse(args)
	if *upto <= 0 {
		return errors.New("names: -upto: name the last chapter you have read")
	}

	s, err := openStore(ctx, *db, *data)
	if err != nil {
		return fmt.Errorf("names: %w", err)
	}
	defer s.Close()
	book, err := s.Book(ctx, *upto)
	if err != nil {
		return fmt.Errorf("names: %w", err)
	}
	if *unsure {
		return printUnsure(ctx, os.Stdout, s, book, *upto)
	}
	entities, conflicts := book.Entities(*upto)
	for _, e := range entities {
		if *kind == "" || e.Kind == *kind {
			printEntity(os.Stdout, e)
		}
	}
	printConflicts(os.Stdout, conflicts)
	return nil
}

func printEntity(w io.Writer, e names.Entity) {
	fmt.Fprintf(w, "%s (%s), %s\n", e.Name, e.Kind, chapterSpan(e.First, e.Last, e.Chapters))
	var others []string
	for _, spelling := range e.Spellings {
		if names.Of(spelling.Text, e.Kind) != names.Of(e.Name, e.Kind) {
			others = append(others, fmt.Sprintf("%s (from %d)", spelling.Text, spelling.First))
		}
	}
	if len(others) > 0 {
		fmt.Fprintf(w, "    also %s\n", strings.Join(others, ", "))
	}
}

func chapterSpan(first, last, count int) string {
	if count == 1 {
		return fmt.Sprintf("chapter %d", first)
	}
	return fmt.Sprintf("%d chapters from %d to %d", count, first, last)
}

func printUnsure(ctx context.Context, w io.Writer, s *library.Library, book *names.Book, upto int) error {
	decisions, err := s.Decisions(ctx)
	if err != nil {
		return fmt.Errorf("names: %w", err)
	}
	count := 0
	for _, d := range decisions {
		if d.Verdict != names.Unsure || !book.Has(d.A) || !book.Has(d.B) || max(book.First(d.A), book.First(d.B)) > upto {
			continue
		}
		count++
		fmt.Fprintf(w, "%s | %s\n", label(book, d.A), label(book, d.B))
		// The reason can draw on chapters that the reader has not reached.
		if d.Seen <= upto {
			fmt.Fprintf(w, "    %s\n", d.Reason)
		}
	}
	fmt.Fprintf(w, "%d pairs. Settle one with: ogcodex decide same|different \"NAME\" \"NAME\"\n", count)
	return nil
}

// label names one name so that decide finds it.
func label(book *names.Book, id names.Name) string {
	return fmt.Sprintf("%s (%s)", book.Spelling(id), book.Kind(id))
}

// printConflicts counts the decisions that others contradict. It names
// none, because they can lie in chapters the reader has not reached.
func printConflicts(w io.Writer, conflicts []names.Conflict) {
	if len(conflicts) > 0 {
		fmt.Fprintf(w, "%d pairs were judged the same, but stay apart because another decision keeps their entities apart\n", len(conflicts))
	}
}

// runDecide stores what a person says about two names.
func runDecide(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("decide", flag.ExitOnError)
	data := flags.String("data", "data", "directory that holds the database")
	db := flags.String("db", "", "database to use (default DATA/codex.db)")
	from := flags.Int("from", 0, "chapter that reveals that the two are one; before it they are shown apart")
	flags.Parse(args)
	if flags.NArg() != 3 || !slices.Contains([]string{"same", "different"}, flags.Arg(0)) {
		return errors.New(`decide: want same or different and two names, as in: decide same "Maren" "Mare"`)
	}

	s, err := openStore(ctx, *db, *data)
	if err != nil {
		return fmt.Errorf("decide: %w", err)
	}
	defer s.Close()
	book, err := s.Book(ctx, store.AllChapters)
	if err != nil {
		return fmt.Errorf("decide: %w", err)
	}
	var pair [2]names.Name
	for i, text := range flags.Args()[1:] {
		if names.Of(text, "character") == names.Narrator {
			return errors.New("decide: chapters can have different narrators, use the narrator command for them")
		}
		if pair[i], err = find(book, text); err != nil {
			return fmt.Errorf("decide: %w", err)
		}
	}
	if pair[0] == pair[1] {
		return errors.New("decide: both are the same name already")
	}
	d := names.Decision{Pair: names.NewPair(pair[0], pair[1]), Verdict: names.Verdict(flags.Arg(0)), By: names.ByPerson}
	if d.Verdict == names.Same {
		d.From = *from
	}
	if err := s.Decide(ctx, d); err != nil {
		return fmt.Errorf("decide: %w", err)
	}
	fmt.Printf("stored: %s and %s are %s\n", label(book, pair[0]), label(book, pair[1]), d.Verdict)
	return nil
}

// runNarrator stores who tells chapters that do not name their narrator.
func runNarrator(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("narrator", flag.ExitOnError)
	data := flags.String("data", "data", "directory that holds the database")
	db := flags.String("db", "", "database to use (default DATA/codex.db)")
	chapters := flags.String("chapters", "", "chapters to settle, as in 1-10 or 2,3,50-52 (required)")
	unset := flags.Bool("clear", false, "take back who tells the chapters")
	flags.Parse(args)
	numbers, err := parseChapters(*chapters)
	if err != nil {
		return fmt.Errorf("narrator: -chapters: %w", err)
	}
	if *unset && flags.NArg() != 0 || !*unset && flags.NArg() != 1 {
		return errors.New(`narrator: want one name or -clear, as in: narrator -chapters 1-10 "Maren"`)
	}

	s, err := openStore(ctx, *db, *data)
	if err != nil {
		return fmt.Errorf("narrator: %w", err)
	}
	defer s.Close()
	c, err := s.Read(ctx, store.AllChapters)
	if err != nil {
		return fmt.Errorf("narrator: %w", err)
	}
	// Only chapters that were read say whether they have such a narrator, so
	// a generous range settles nothing about chapters that come later.
	var told []int
	for _, m := range c.Mentions() {
		if m.IsNarrator() && slices.Contains(numbers, m.Chapter) {
			told = append(told, m.Chapter)
		}
	}
	if len(told) == 0 {
		return errors.New("narrator: none of these chapters has a narrator without a name")
	}
	var id names.Name
	if !*unset {
		book, err := s.Book(ctx, store.AllChapters)
		if err != nil {
			return fmt.Errorf("narrator: %w", err)
		}
		if id, err = find(book, flags.Arg(0)); err != nil {
			return fmt.Errorf("narrator: %w", err)
		}
	}
	if err := s.SetNarrator(ctx, id, told); err != nil {
		return fmt.Errorf("narrator: %w", err)
	}
	if *unset {
		fmt.Printf("nobody is stored as the narrator of chapters %s\n", ranges(told))
	} else {
		fmt.Printf("stored: %s tells chapters %s\n", flags.Arg(0), ranges(told))
	}
	return nil
}

// runKind stores what kind of thing a name stands for.
func runKind(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("kind", flag.ExitOnError)
	data := flags.String("data", "data", "directory that holds the database")
	db := flags.String("db", "", "database to use (default DATA/codex.db)")
	unset := flags.Bool("clear", false, "take back the kind that was stored")
	flags.Parse(args)
	if *unset && flags.NArg() != 1 || !*unset && (flags.NArg() != 2 || !slices.Contains(novel.EntityKinds, flags.Arg(1))) {
		return fmt.Errorf(`kind: want a name and one of %s, as in: kind "Maren" character, or -clear and a name`, strings.Join(novel.EntityKinds, ", "))
	}

	s, err := openStore(ctx, *db, *data)
	if err != nil {
		return fmt.Errorf("kind: %w", err)
	}
	defer s.Close()
	book, err := s.Book(ctx, store.AllChapters)
	if err != nil {
		return fmt.Errorf("kind: %w", err)
	}
	id, err := find(book, flags.Arg(0))
	if err != nil {
		return fmt.Errorf("kind: %w", err)
	}
	if err := s.SetKind(ctx, names.Filing{Name: id, Kind: flags.Arg(1)}); err != nil {
		return fmt.Errorf("kind: %w", err)
	}
	if *unset {
		fmt.Printf("no kind is stored for %s\n", book.Spelling(id))
	} else {
		fmt.Printf("stored: %s is of kind %s\n", book.Spelling(id), flags.Arg(1))
	}
	return nil
}

// find returns the one name that a person means by text.
func find(book *names.Book, text string) (names.Name, error) {
	found := book.Find(text)
	switch len(found) {
	case 0:
		return names.Name{}, fmt.Errorf("no chapter lists %q", text)
	case 1:
		return found[0], nil
	}
	var options []string
	for _, id := range found {
		options = append(options, fmt.Sprintf("%q", label(book, id)))
	}
	return names.Name{}, fmt.Errorf("%q names several things, say which: %s", text, strings.Join(options, " or "))
}

func dbPath(db, data string) string { return cmp.Or(db, filepath.Join(data, "codex.db")) }

func openStore(ctx context.Context, db, data string) (*library.Library, error) {
	s, err := store.Open(ctx, dbPath(db, data))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s is missing, make it with the build command", dbPath(db, data))
	}
	if err != nil {
		return nil, err
	}
	return library.Of(ctx, s)
}
