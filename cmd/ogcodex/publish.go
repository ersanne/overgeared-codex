package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"strings"

	"overgeared-codex/internal/companion"
	"overgeared-codex/internal/site"
)

// runPublish writes the pages as files that any web host can serve.
func runPublish(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("publish", flag.ExitOnError)
	dataDir := flags.String("data", "data", "data directory")
	db := flags.String("db", "", "database (default: DATA/codex.db)")
	out := flags.String("out", "", "directory to write the site to: a new one, or one that holds an earlier site")
	base := flags.String("base", "", "path of the site on its host, such as /REPOSITORY on GitHub Pages (default: the path of -url, or the root)")
	address := flags.String("url", "", "address that the site will have, such as https://example.org: search engines and previews of links are told it")
	from := flags.String("from", "", "directory with the files of the export command, to publish instead of a database")
	flags.Parse(args)
	if *out == "" {
		return errors.New("publish: give the directory for the site with -out")
	}
	at, err := site.Locate(*address, *base)
	if err != nil {
		return fmt.Errorf("publish: -url and -base: %w", err)
	}
	source, done, err := openSource(ctx, *from, *db, *dataDir)
	if err != nil {
		return fmt.Errorf("publish: %w", err)
	}
	defer done()

	program, err := site.Compile(ctx)
	if err != nil {
		return fmt.Errorf("publish: %w", err)
	}
	files, err := site.Files(ctx, source, program, at)
	if err != nil {
		return fmt.Errorf("publish: %w", err)
	}
	if err := site.Write(*out, files); err != nil {
		return fmt.Errorf("publish: %w", err)
	}
	var data, total int
	for name, content := range files {
		total += len(content)
		if strings.HasPrefix(name, "data/chapters-") {
			data += len(content)
		}
	}
	fmt.Printf("wrote the site to %s: %.1f MB, of which %.1f MB are facts from the chapters\n", *out, float64(total)/1e6, float64(data)/1e6)
	return nil
}

// openSource returns what the pages are made from: the files that the export
// command wrote to from, or a database if from is empty.
func openSource(ctx context.Context, from, db, data string) (companion.Source, func(), error) {
	if from != "" {
		l, err := site.Read(from)
		return l, func() {}, err
	}
	s, err := openStore(ctx, db, data)
	if err != nil {
		return nil, nil, err
	}
	return s, func() { s.Close() }, nil
}

// runExport writes the facts of the chapters as files that can be public:
// without sentences, and with nothing from chapters after the last one asked
// for.
func runExport(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("export", flag.ExitOnError)
	dataDir := flags.String("data", "data", "data directory")
	db := flags.String("db", "", "database (default: DATA/codex.db)")
	out := flags.String("out", "site-data", "directory to write the files to, in place of the earlier ones there")
	upto := flags.Int("upto", 0, "last chapter to write (default: all)")
	flags.Parse(args)
	s, err := openStore(ctx, *db, *dataDir)
	if err != nil {
		return fmt.Errorf("export: %w", err)
	}
	defer s.Close()
	if err := keepsSortings(ctx, s, *out); err != nil {
		return fmt.Errorf("export: %w", err)
	}
	files, err := site.Data(ctx, s, *upto)
	if err != nil {
		return fmt.Errorf("export: %w", err)
	}
	if err := site.WriteData(*out, files); err != nil {
		return fmt.Errorf("export: %w", err)
	}
	total := 0
	for _, content := range files {
		total += len(content)
	}
	fmt.Printf("wrote %d files to %s: %.1f MB of facts, without sentences\n", len(files), *out, float64(total)/1e6)
	return nil
}
