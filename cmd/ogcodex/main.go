// Command ogcodex turns the chapters of a light novel into a record of its
// characters and world.
package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"maps"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"

	"overgeared-codex/internal/companion"
	"overgeared-codex/internal/corpus"
	"overgeared-codex/internal/epub"
	"overgeared-codex/internal/eval"
	"overgeared-codex/internal/extract"
	"overgeared-codex/internal/jsonfile"
	"overgeared-codex/internal/library"
	"overgeared-codex/internal/novel"
	"overgeared-codex/internal/review"
	"overgeared-codex/internal/textmatch"
)

const usage = `usage:
  ogcodex import [-data DIR] BOOK.epub...
  ogcodex extract -chapters LIST [-data DIR] [-out DIR] [-model ID] [-effort LEVEL] [-parallel N] [-previous] [-force] [-batch]
  ogcodex fill [-results DIR] [-chapters LIST] [-least N] [-model ID] [-effort LEVEL] [-parallel N] [-send] [-data DIR]
  ogcodex recheck [-results DIR] [-chapters LIST] [-list] [-write] [-data DIR]
  ogcodex build [-results DIR] [-corrections DIR] [-data DIR] [-db FILE]
  ogcodex resolve [-model ID] [-effort LEVEL] [-send] [-data DIR] [-db FILE]
  ogcodex names -upto CHAPTER [-kind KIND] [-unsure] [-data DIR] [-db FILE]
  ogcodex decide [-from CHAPTER] [-data DIR] [-db FILE] same|different NAME NAME
  ogcodex narrator -chapters LIST [-clear] [-data DIR] [-db FILE] [NAME]
  ogcodex kind [-clear] [-data DIR] [-db FILE] NAME [KIND]
  ogcodex sort [-clear] [-data DIR] [-db FILE] NAME [SORT]
  ogcodex sort -race [-from CHAPTER] [-clear] [-data DIR] [-db FILE] NAME [RACE...]
  ogcodex sort -member [-from CHAPTER] [-as LABEL] [-clear] [-data DIR] [-db FILE] NAME [FACTION]
  ogcodex sort -part [-from CHAPTER] [-as former] [-clear] [-data DIR] [-db FILE] FACTION [WHOLE]
  ogcodex sort -world [-clear] [-data DIR] [-db FILE] FACTION [game|earth]
  ogcodex sort -take DIR [-data DIR] [-db FILE]
  ogcodex companion [-edit] [-data DIR] [-db FILE] [-from DIR] [-addr HOST:PORT]
  ogcodex export [-out DIR] [-upto CHAPTER] [-data DIR] [-db FILE]
  ogcodex publish -out DIR [-base PATH] [-data DIR] [-db FILE] [-from DIR]
  ogcodex demo [-db FILE] [-chapters N]
  ogcodex review -chapters LIST -runs DIR[,DIR...] [-data DIR] [-gold DIR] [-addr HOST:PORT]
  ogcodex eval -runs DIR[,DIR...] [-chapters LIST] [-data DIR] [-gold DIR]
  ogcodex candidates -chapters LIST -runs DIR[,DIR...] [-data DIR] [-gold DIR] [-out FILE]
  ogcodex verdicts [-data DIR] [-gold DIR] FILE

LIST names chapters, as in 1-10 or 2,3,50-52.

Run a command with -h for its flags.`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	var err error
	switch os.Args[1] {
	case "import":
		err = runImport(os.Args[2:])
	case "extract":
		err = runExtract(ctx, os.Args[2:])
	case "fill":
		err = runFill(ctx, os.Args[2:])
	case "recheck":
		err = runRecheck(os.Args[2:])
	case "build":
		err = runBuild(ctx, os.Args[2:])
	case "resolve":
		err = runResolve(ctx, os.Args[2:])
	case "names":
		err = runNames(ctx, os.Args[2:])
	case "decide":
		err = runDecide(ctx, os.Args[2:])
	case "narrator":
		err = runNarrator(ctx, os.Args[2:])
	case "kind":
		err = runKind(ctx, os.Args[2:])
	case "sort":
		err = runSort(ctx, os.Args[2:])
	case "companion":
		err = runCompanion(ctx, os.Args[2:])
	case "export":
		err = runExport(ctx, os.Args[2:])
	case "publish":
		err = runPublish(ctx, os.Args[2:])
	case "demo":
		err = runDemo(ctx, os.Args[2:])
	case "review":
		err = runReview(ctx, os.Args[2:])
	case "eval":
		err = runEval(os.Args[2:])
	case "candidates":
		err = runCandidates(os.Args[2:])
	case "verdicts":
		err = runVerdicts(os.Args[2:])
	default:
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "ogcodex:", err)
		os.Exit(1)
	}
}

func runImport(args []string) error {
	flags := flag.NewFlagSet("import", flag.ExitOnError)
	data := flags.String("data", "data", "directory that holds the chapters and the results")
	flags.Parse(args)
	if flags.NArg() == 0 {
		return errors.New("import: name at least one EPUB file")
	}

	var imported, duplicates, empty []int
	var skipped []string
	seen := map[int]bool{}
	for _, file := range flags.Args() {
		res, err := epub.Read(file)
		if err != nil {
			return err
		}
		for _, ch := range res.Chapters {
			if seen[ch.Number] {
				duplicates = append(duplicates, ch.Number)
				continue
			}
			seen[ch.Number] = true
			if err := corpus.Save(filepath.Join(*data, "chapters"), ch); err != nil {
				return err
			}
			imported = append(imported, ch.Number)
		}
		empty = append(empty, res.Empty...)
		for _, doc := range res.Skipped {
			skipped = append(skipped, fmt.Sprintf("%s#%s (%d characters)", filepath.Base(file), doc.Path, doc.Chars))
		}
	}

	// The summary names numbers and files only. It shows no text, so that
	// it cannot give away chapters the reader has not reached.
	fmt.Printf("imported %d chapters: %s\n", len(imported), ranges(imported))
	if missing := gaps(imported); len(missing) > 0 {
		fmt.Printf("missing: %s\n", ranges(missing))
	}
	if len(duplicates) > 0 {
		fmt.Printf("found more than once, kept the first: %s\n", ranges(duplicates))
	}
	if len(empty) > 0 {
		fmt.Printf("headings without text: %s\n", ranges(empty))
	}
	if len(skipped) > 0 {
		fmt.Printf("documents without a chapter heading:\n  %s\n", strings.Join(skipped, "\n  "))
	}
	return nil
}

func runExtract(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("extract", flag.ExitOnError)
	data := flags.String("data", "data", "directory that holds the chapters and the results")
	out := flags.String("out", "", "directory for the results (default DATA/extractions)")
	chapters := flags.String("chapters", "", "chapters to extract, such as 1-10 or 2,3,50-52 (required)")
	model := flags.String("model", "claude-opus-5-6", "model to extract with")
	effort := flags.String("effort", "medium", "how much the model thinks: low, medium, high, xhigh or max")
	parallel := flags.Int("parallel", 4, "number of chapters to extract at once")
	previous := flags.Bool("previous", false, "also show the model the ending of the previous chapter")
	force := flags.Bool("force", false, "extract chapters again that already have a result")
	batch := flags.Bool("batch", false, "use the Batch API: half the price, but the results can take up to 24 hours")
	flags.Parse(args)

	numbers, err := parseChapters(*chapters)
	if err != nil {
		return fmt.Errorf("extract: -chapters: %w", err)
	}
	if *out == "" {
		*out = filepath.Join(*data, "extractions")
	}
	x := &extraction{
		extractor: extract.Extractor{Client: anthropic.NewClient(), Model: *model, Effort: *effort},
		chapters:  filepath.Join(*data, "chapters"),
		out:       *out,
		previous:  *previous,
		force:     *force,
	}
	if *batch {
		err = x.batch(ctx, numbers, time.Minute)
	} else {
		err = x.now(ctx, numbers, *parallel)
	}
	if err != nil {
		return fmt.Errorf("extract: %w", err)
	}
	return nil
}

// The texts that a problem quotes from the result.
var quotedText = regexp.MustCompile(`"(\\.|[^"\\])*"`)

// runRecheck applies the current checks to stored results, which carry the
// problems that the checks of their day found.
func runRecheck(args []string) error {
	flags := flag.NewFlagSet("recheck", flag.ExitOnError)
	data := flags.String("data", "data", "directory that holds the chapters and the results")
	dir := flags.String("results", "", "directory of the results to check (default DATA/extractions)")
	chapters := flags.String("chapters", "", "chapters to check, such as 1-10 or 2,3,50-52 (default: all that have a result)")
	list := flags.Bool("list", false, "also list every flagged entity and event by its place in the result")
	write := flags.Bool("write", false, "store the problems found in the results")
	flags.Parse(args)

	if *dir == "" {
		*dir = filepath.Join(*data, "extractions")
	}
	numbers, err := stored(*dir)
	if err != nil {
		return fmt.Errorf("recheck: %w", err)
	}
	if *chapters != "" {
		if numbers, err = parseChapters(*chapters); err != nil {
			return fmt.Errorf("recheck: -chapters: %w", err)
		}
	}
	if len(numbers) == 0 {
		return fmt.Errorf("recheck: no results in %s", *dir)
	}

	// A problem is counted without the text it quotes, which belongs to
	// the story.
	where := map[string][]int{}
	var places []string
	entities, events, flagged := 0, 0, 0
	note := func(n int, place string, problems []string) {
		for _, p := range problems {
			p = quotedText.ReplaceAllString(p, "…")
			where[p] = append(where[p], n)
			places = append(places, fmt.Sprintf("chapter %d, %s: %s", n, place, p))
		}
	}
	for _, n := range numbers {
		var x novel.Extraction
		if err := jsonfile.Read(corpus.Path(*dir, n), &x); err != nil {
			return fmt.Errorf("recheck: %w", err)
		}
		ch, err := corpus.Load(filepath.Join(*data, "chapters"), n)
		if err != nil {
			return fmt.Errorf("recheck: chapter %d: %w", n, err)
		}
		x = extract.Recheck(x, ch.Text)
		if *write {
			if err := jsonfile.Write(corpus.Path(*dir, n), x); err != nil {
				return fmt.Errorf("recheck: %w", err)
			}
		}
		entities, events, flagged = entities+len(x.Entities), events+len(x.Events), flagged+x.Flagged()
		for i, e := range x.Entities {
			note(n, fmt.Sprintf("entity %d", i), e.Problems)
		}
		for i, e := range x.Events {
			note(n, fmt.Sprintf("event %d", i), e.Problems)
		}
	}

	fmt.Printf("%s, chapters %s: %d of %d entities and events flagged\n", *dir, ranges(numbers), flagged, entities+events)
	problems := slices.SortedFunc(maps.Keys(where), func(a, b string) int {
		return cmp.Or(len(where[b])-len(where[a]), strings.Compare(a, b))
	})
	for _, p := range problems {
		fmt.Printf("%5d  %s (chapters %s)\n", len(where[p]), p, ranges(where[p]))
	}
	if *list {
		fmt.Println()
		for _, place := range places {
			fmt.Println(place)
		}
	}
	return nil
}

// runReview serves the page on which the answer key is made.
func runReview(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("review", flag.ExitOnError)
	data := flags.String("data", "data", "directory that holds the chapters and the results")
	gold := flags.String("gold", "", "directory of the answer key (default DATA/gold)")
	chapters := flags.String("chapters", "", "chapters to review, such as 1-10 or 2,3,50-52 (required)")
	runs := flags.String("runs", "", "directories of the extraction runs to judge, separated by commas (required)")
	addr := flags.String("addr", "127.0.0.1:8321", "address to serve the page on")
	flags.Parse(args)

	numbers, err := parseChapters(*chapters)
	if err != nil {
		return fmt.Errorf("review: -chapters: %w", err)
	}
	sources, err := parseRuns(*runs)
	if err != nil {
		return fmt.Errorf("review: %w", err)
	}
	if *gold == "" {
		*gold = filepath.Join(*data, "gold")
	}
	server := &review.Server{Chapters: filepath.Join(*data, "chapters"), Gold: *gold, Runs: sources, Numbers: numbers}
	if err := server.Check(); err != nil {
		return fmt.Errorf("review: %w", err)
	}

	return serve(ctx, "review", *addr, server.Handler(), func(at net.Addr) {
		fmt.Printf("review %d chapters at http://%s (Ctrl-C stops), answer key in %s\n", len(numbers), at, *gold)
	})
}

// runCompanion serves the pages on which a reader looks things up. It prints
// no names, so it needs no chapter: the pages ask for one.
func runCompanion(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("companion", flag.ExitOnError)
	data := flags.String("data", "data", "directory that holds the database")
	db := flags.String("db", "", "database to use (default DATA/codex.db)")
	addr := flags.String("addr", "127.0.0.1:8322", "address to serve the pages on")
	edit := flags.Bool("edit", false, "offer to correct what the pages show; whoever reaches the address can do so")
	from := flags.String("from", "", "directory with the files of the export command, to read instead of a database")
	flags.Parse(args)

	source, done, err := openSource(ctx, *from, *db, *data)
	if err != nil {
		return fmt.Errorf("companion: %w", err)
	}
	defer done()
	server := &companion.Server{Source: source, Quoteless: *from != ""}
	var corrections string
	if *edit {
		s, ok := source.(*library.Library)
		if !ok {
			return errors.New("companion: -edit needs a database, and not the files of the export command")
		}
		server.Editor = s
		if s.Origin().Results == "" {
			return fmt.Errorf("companion: -edit: %w", library.ErrNoFiles)
		}
		corrections = s.Origin().Corrections
	}
	return serve(ctx, "companion", *addr, server.Handler(), func(at net.Addr) {
		fmt.Printf("the companion is at http://%s (Ctrl-C stops)\n", at)
		if *edit {
			fmt.Printf("corrections go to %s\n", corrections)
		}
	})
}

// serve answers requests at addr until ctx ends. It calls ready once the
// address is open.
func serve(ctx context.Context, command, addr string, handler http.Handler, ready func(net.Addr)) error {
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("%s: %w", command, err)
	}
	ready(listener.Addr())
	web := &http.Server{Handler: handler}
	go func() {
		<-ctx.Done()
		web.Close()
	}()
	if err := web.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("%s: %w", command, err)
	}
	return nil
}

// runEval scores runs against the answer key. It prints counts only, and
// nothing of what the chapters say.
func runEval(args []string) error {
	flags := flag.NewFlagSet("eval", flag.ExitOnError)
	data := flags.String("data", "data", "directory that holds the chapters and the results")
	gold := flags.String("gold", "", "directory of the answer key (default DATA/gold)")
	chapters := flags.String("chapters", "", "chapters to score (default: every chapter with an answer key)")
	runs := flags.String("runs", "", "directories of the extraction runs to score, separated by commas (required)")
	flags.Parse(args)

	sources, err := parseRuns(*runs)
	if err != nil {
		return fmt.Errorf("eval: %w", err)
	}
	if *gold == "" {
		*gold = filepath.Join(*data, "gold")
	}
	var numbers []int
	if *chapters != "" {
		if numbers, err = parseChapters(*chapters); err != nil {
			return fmt.Errorf("eval: -chapters: %w", err)
		}
	} else if numbers, err = stored(*gold); err != nil {
		return fmt.Errorf("eval: %w", err)
	}
	if len(numbers) == 0 {
		return fmt.Errorf("eval: no answer key in %s yet: make one with the review command", *gold)
	}

	type result struct {
		score    eval.Score
		unscored int
		unplaced int
		flagged  int
		output   int64
		absent   []int
	}
	results := make([]result, len(sources))
	for i := range results {
		results[i].score = eval.Score{}
	}
	var tally eval.Tally
	judges := map[string]bool{}
	for _, n := range numbers {
		ch, err := corpus.Load(filepath.Join(*data, "chapters"), n)
		if err != nil {
			return fmt.Errorf("eval: chapter %d: %w", n, err)
		}
		text := textmatch.NewText(ch.Text)
		key, err := eval.Load(*gold, n, text)
		if err != nil {
			return fmt.Errorf("eval: %w", err)
		}
		tally.Add(key.Tally())
		if key.Judge != "" {
			judges[key.Judge] = true
		}
		for i, source := range sources {
			run, x, err := source.Run(n, text)
			if errors.Is(err, fs.ErrNotExist) {
				results[i].absent = append(results[i].absent, n)
				continue
			}
			if err != nil {
				return fmt.Errorf("eval: %w", err)
			}
			results[i].score.Add(key.Score(run.Claims, text))
			results[i].unscored += run.Unscored
			results[i].unplaced += run.Unplaced()
			results[i].flagged += x.Flagged()
			results[i].output += x.Usage.Output
		}
	}

	fmt.Printf("answer key: %s, chapters %s, %d right and %d wrong items\n", *gold, ranges(numbers), tally.Right, tally.Wrong)
	fmt.Printf("verdicts: %d by a person, %d by code (names), %d by a model that no person has checked", tally.Person, tally.Code, tally.Model)
	if len(judges) > 0 {
		fmt.Printf(" (%s)", strings.Join(slices.Sorted(maps.Keys(judges)), ", "))
	}
	fmt.Println()
	if tally.Checked > 0 || tally.Sampled > 0 {
		fmt.Printf("a person decided on %d verdicts of the model and overruled %d. Of the %d drawn as a sample: %d checked, %d overruled\n",
			tally.Checked, tally.Overruled, tally.Sampled, tally.SampleChecked, tally.SampleOverruled)
	}
	if tally.Waiting > 0 {
		fmt.Printf("%d items that the model left to a person have no verdict yet and do not count\n", tally.Waiting)
	}
	fmt.Println()
	width := len("run")
	for _, source := range sources {
		width = max(width, len(source.Name))
	}
	fmt.Printf("%-*s  %-5s  %5s  %5s  %6s  %8s  %9s  %6s\n", width, "run", "kind", "right", "wrong", "missed", "unjudged", "precision", "recall")
	var notes []string
	var incomplete []string
	unjudged := false
	for i, source := range sources {
		r := results[i]
		if len(r.absent) > 0 {
			// A run scored on fewer chapters cannot be compared with the others.
			incomplete = append(incomplete, fmt.Sprintf("%s has no result for chapters %s", source.Name, ranges(r.absent)))
			continue
		}
		name := source.Name
		for _, kind := range eval.Kinds {
			c := r.score[kind]
			unjudged = unjudged || c.Unjudged > 0
			fmt.Printf("%-*s  %-5s  %5d  %5d  %6d  %8d  %9s  %6s\n", width, name, kind,
				c.Right, c.Wrong, c.Missed, c.Unjudged, percent(c.Precision()), percent(c.Recall()))
			name = ""
		}
		notes = append(notes, fmt.Sprintf("%s: %d flagged by the checks, %d claims not scored, %d values not in their quote, %d output tokens",
			source.Name, r.flagged, r.unscored, r.unplaced, r.output))
	}

	fmt.Printf("\n%s\n", strings.Join(notes, "\n"))
	fmt.Println(`
precision: share of a run's judged claims that are right. recall: share of the answer key that the run found.
wrong includes values and links whose quote is not in the chapter, and names that the chapter does not hold.
not scored: values and links about entities that the chapter does not name.
not in their quote: values that the run's quote does not hold as written. One counts as the same value
of the answer key if the key places exactly one in the text, and toward precision only if not.`)
	if unjudged {
		fmt.Println("unjudged claims count for neither: judge them with the review command to make the comparison fair.")
	}
	if len(incomplete) > 0 {
		return fmt.Errorf("eval: %s", strings.Join(incomplete, "; "))
	}
	return nil
}

// runCandidates writes what the runs claim about chapters into a file for
// a judge other than the review page, such as a model. The file holds
// passages of the chapters, and neither the runs that made a claim nor the
// verdicts so far, so that the judge decides on the text alone.
func runCandidates(args []string) error {
	flags := flag.NewFlagSet("candidates", flag.ExitOnError)
	data := flags.String("data", "data", "directory that holds the chapters and the results")
	gold := flags.String("gold", "", "directory of the answer key (default DATA/gold)")
	chapters := flags.String("chapters", "", "chapters to list, such as 1-10 or 2,3,50-52 (required)")
	runs := flags.String("runs", "", "directories of the extraction runs, separated by commas (required)")
	out := flags.String("out", "", "file to write (default DATA/candidates.json)")
	flags.Parse(args)

	numbers, err := parseChapters(*chapters)
	if err != nil {
		return fmt.Errorf("candidates: -chapters: %w", err)
	}
	sources, err := parseRuns(*runs)
	if err != nil {
		return fmt.Errorf("candidates: %w", err)
	}
	if *gold == "" {
		*gold = filepath.Join(*data, "gold")
	}
	if *out == "" {
		*out = filepath.Join(*data, "candidates.json")
	}

	type candidate struct {
		// ID numbers the candidates of a chapter in this file.
		ID         int       `json:"id"`
		Item       eval.Item `json:"item"`
		Attributes []string  `json:"attributes,omitempty"`
		Values     []string  `json:"values,omitempty"`
		// Quote is the passage a run gave as evidence, and Place the text
		// around the value, which stands between « and ».
		Quote string `json:"quote,omitempty"`
		Place string `json:"place,omitempty"`
	}
	type chapter struct {
		Chapter    int         `json:"chapter"`
		Candidates []candidate `json:"candidates"`
	}
	var file struct {
		Chapters []chapter `json:"chapters"`
	}
	total := 0
	for _, n := range numbers {
		ch, err := corpus.Load(filepath.Join(*data, "chapters"), n)
		if err != nil {
			return fmt.Errorf("candidates: chapter %d: %w", n, err)
		}
		text := textmatch.NewText(ch.Text)
		key, err := eval.Load(*gold, n, text)
		if err != nil {
			return fmt.Errorf("candidates: %w", err)
		}
		var claims []eval.Run
		for _, source := range sources {
			run, _, err := source.Run(n, text)
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return fmt.Errorf("candidates: %w", err)
			}
			claims = append(claims, run)
		}
		original := func(span textmatch.Span) string {
			start, end := text.OriginalSpan(span)
			return text.Original[start:end]
		}
		entry := chapter{Chapter: n, Candidates: []candidate{}}
		for i, c := range key.Pool(claims, text) {
			cand := candidate{ID: i + 1, Item: c.Item, Attributes: c.Attributes, Values: c.Values}
			var quote []string
			for _, span := range c.Evidence {
				quote = append(quote, original(span))
			}
			cand.Quote = strings.Join(quote, " [...] ")
			if span, ok := c.Span(); ok {
				const around = 60
				before := textmatch.Span{Start: max(span.Start-around, 0), End: span.Start}
				after := textmatch.Span{Start: span.End, End: min(span.End+around, len(text.Norm))}
				cand.Place = original(before) + "«" + original(span) + "»" + original(after)
			}
			entry.Candidates = append(entry.Candidates, cand)
		}
		total += len(entry.Candidates)
		file.Chapters = append(file.Chapters, entry)
	}
	if err := jsonfile.Write(*out, file); err != nil {
		return fmt.Errorf("candidates: %w", err)
	}
	fmt.Printf("%d candidates of %d chapters in %s\n", total, len(numbers), *out)
	return nil
}

// runVerdicts records in the answer key what a model says about the items
// of chapters. It prints counts only.
func runVerdicts(args []string) error {
	flags := flag.NewFlagSet("verdicts", flag.ExitOnError)
	data := flags.String("data", "data", "directory that holds the chapters and the results")
	gold := flags.String("gold", "", "directory of the answer key (default DATA/gold)")
	flags.Parse(args)
	if flags.NArg() != 1 {
		return errors.New("verdicts: name the file that holds the verdicts")
	}
	if *gold == "" {
		*gold = filepath.Join(*data, "gold")
	}
	var file eval.Suggestions
	if err := jsonfile.Read(flags.Arg(0), &file); err != nil {
		return fmt.Errorf("verdicts: %w", err)
	}
	if file.Judge == "" {
		return errors.New("verdicts: the file does not name its judge")
	}

	// Every chapter is checked before any key is written.
	keys := make([]*eval.Gold, len(file.Chapters))
	done := make([]eval.Applied, len(file.Chapters))
	for i, chapter := range file.Chapters {
		ch, err := corpus.Load(filepath.Join(*data, "chapters"), chapter.Chapter)
		if err != nil {
			return fmt.Errorf("verdicts: chapter %d: %w", chapter.Chapter, err)
		}
		text := textmatch.NewText(ch.Text)
		if keys[i], err = eval.Load(*gold, chapter.Chapter, text); err != nil {
			return fmt.Errorf("verdicts: %w", err)
		}
		if done[i], err = keys[i].Apply(file.Judge, chapter.Verdicts, text); err != nil {
			return fmt.Errorf("verdicts: %w", err)
		}
	}
	for i, key := range keys {
		if err := key.Save(*gold); err != nil {
			return fmt.Errorf("verdicts: %w", err)
		}
		d := done[i]
		fmt.Printf("chapter %d: %d right, %d wrong, %d unsure, %d proposed as missed, %d left as judged before\n",
			key.Chapter, d.Right, d.Wrong, d.Unsure, d.Proposed, d.Kept)
	}
	fmt.Printf("\nverdicts of %s are in %s. The review page shows what is left for a person when it is set to show \"to do\".\n", file.Judge, *gold)
	return nil
}

func percent(share float64, ok bool) string {
	if !ok {
		return "-"
	}
	return fmt.Sprintf("%.0f%%", share*100)
}

// parseRuns reads the directories of the -runs flag.
func parseRuns(list string) ([]eval.Source, error) {
	var dirs []string
	for dir := range strings.SplitSeq(list, ",") {
		if dir = strings.TrimSpace(dir); dir == "" {
			continue
		}
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			return nil, fmt.Errorf("-runs: %s is not a directory", dir)
		}
		dirs = append(dirs, dir)
	}
	if len(dirs) == 0 {
		return nil, errors.New("-runs: name the directory of at least one extraction run")
	}
	return eval.Sources(dirs), nil
}

// stored lists the chapters that have a file in dir.
func stored(dir string) ([]int, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var numbers []int
	for _, entry := range entries {
		name, isJSON := strings.CutSuffix(entry.Name(), ".json")
		if n, err := strconv.Atoi(name); isJSON && err == nil {
			numbers = append(numbers, n)
		}
	}
	slices.Sort(numbers)
	return numbers, nil
}

// parseChapters reads a list of chapters and ranges such as "2,3,50-52"
// into ascending numbers without repeats.
func parseChapters(s string) ([]int, error) {
	var numbers []int
	for part := range strings.SplitSeq(s, ",") {
		from, to, err := parseRange(strings.TrimSpace(part))
		if err != nil {
			return nil, err
		}
		for n := from; n <= to; n++ {
			numbers = append(numbers, n)
		}
	}
	slices.Sort(numbers)
	return slices.Compact(numbers), nil
}

// parseRange reads "3-9" or "7".
func parseRange(s string) (from, to int, err error) {
	first, last, isRange := strings.Cut(s, "-")
	if !isRange {
		last = first
	}
	from, errFrom := strconv.Atoi(first)
	to, errTo := strconv.Atoi(last)
	if errFrom != nil || errTo != nil || from < 0 || to < from {
		return 0, 0, fmt.Errorf("want chapters such as 7, 1-10 or 2,3,50-52, got %q", s)
	}
	return from, to, nil
}

// ranges formats numbers compactly, as in "1-3, 7".
func ranges(numbers []int) string {
	if len(numbers) == 0 {
		return "none"
	}
	sorted := slices.Compact(slices.Sorted(slices.Values(numbers)))
	var parts []string
	for i := 0; i < len(sorted); {
		j := i
		for j+1 < len(sorted) && sorted[j+1] == sorted[j]+1 {
			j++
		}
		if i == j {
			parts = append(parts, strconv.Itoa(sorted[i]))
		} else {
			parts = append(parts, fmt.Sprintf("%d-%d", sorted[i], sorted[j]))
		}
		i = j + 1
	}
	return strings.Join(parts, ", ")
}

// gaps returns the numbers that are absent between the smallest and the
// largest of numbers.
func gaps(numbers []int) []int {
	if len(numbers) == 0 {
		return nil
	}
	var missing []int
	for n := slices.Min(numbers); n < slices.Max(numbers); n++ {
		if !slices.Contains(numbers, n) {
			missing = append(missing, n)
		}
	}
	return missing
}
