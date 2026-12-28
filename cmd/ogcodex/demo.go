package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"overgeared-codex/internal/corpus"
	"overgeared-codex/internal/demo"
	"overgeared-codex/internal/jsonfile"
	"overgeared-codex/internal/library"
	"overgeared-codex/internal/store"
)

// runDemo writes an invented novel into a database.
func runDemo(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("demo", flag.ExitOnError)
	standard := filepath.Join("data", "demo.db")
	db := flags.String("db", standard, "database to write")
	chapters := flags.Int("chapters", 450, "number of the last chapter")
	flags.Parse(args)
	if *chapters < 1 {
		return errors.New("demo: -chapters: want at least 1")
	}
	// Building replaces the chapters of a database, which must not happen to
	// one that holds a real novel.
	files := strings.TrimSuffix(*db, filepath.Ext(*db)) + "-files"
	for _, path := range []string{*db, files} {
		if _, err := os.Stat(path); filepath.Clean(*db) != standard && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("demo: %s exists, and only %s and its files are replaced", path, standard)
		}
	}

	s, err := store.Create(ctx, *db)
	if err != nil {
		return fmt.Errorf("demo: %w", err)
	}
	defer s.Close()
	origin := store.Origin{Results: filepath.Join(files, "results"), Corrections: filepath.Join(files, "corrections")}
	if err := os.RemoveAll(origin.Results); err != nil {
		return fmt.Errorf("demo: %w", err)
	}
	var numbers []int
	for _, x := range demo.Novel(*chapters) {
		if err := jsonfile.Write(corpus.Path(origin.Results, x.Chapter), x); err != nil {
			return fmt.Errorf("demo: %w", err)
		}
		numbers = append(numbers, x.Chapter)
	}
	if _, _, err := library.Build(ctx, s, origin, numbers); err != nil {
		return fmt.Errorf("demo: %w", err)
	}
	l, err := library.Of(ctx, s)
	if err == nil {
		err = l.Decide(ctx, demo.Decisions()...)
	}
	if err == nil {
		err = l.Sort(ctx, demo.Sortings()...)
	}
	if err != nil {
		return fmt.Errorf("demo: %w", err)
	}
	fmt.Printf("wrote %d invented chapters into %s, open them with: ogcodex companion -edit -db %s\n", len(numbers), *db, *db)
	return nil
}
