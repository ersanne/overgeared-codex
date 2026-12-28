package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"slices"
	"strings"

	"overgeared-codex/internal/library"
	"overgeared-codex/internal/names"
	"overgeared-codex/internal/site"
	"overgeared-codex/internal/store"
)

// raceLabels are the words that can stand before a race.
var raceLabels = []string{"half", "former"}

// runSort stores what sort of thing a name is, of which race somebody is, to
// which faction they belong, of which faction another is a part, or in which world it is.
func runSort(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("sort", flag.ExitOnError)
	data := flags.String("data", "data", "directory that holds the database")
	db := flags.String("db", "", "database to use (default DATA/codex.db)")
	race := flags.Bool("race", false, `say of which race somebody is, as in "half demon" or "elf/wood elf"`)
	member := flags.Bool("member", false, "say to which faction somebody belongs")
	part := flags.Bool("part", false, "say of which faction another one is a part, as knights are of a kingdom")
	world := flags.Bool("world", false, "say whether a faction is in the game or on earth")
	from := flags.Int("from", 0, "with -race, -member or -part: chapter that states it (default: known from the start)")
	as := flags.String("as", "", `with -member: what somebody is there, as in 9th or "former 9th"; with -part: former, if it is a part no more`)
	unset := flags.Bool("clear", false, "take back what was stored")
	take := flags.String("take", "", "take over the sorts, races and factions from a directory of the export command, except where you said something else")
	flags.Parse(args)

	s, err := openStore(ctx, *db, *data)
	if err != nil {
		return fmt.Errorf("sort: %w", err)
	}
	defer s.Close()
	if *take != "" {
		if err := takeSortings(ctx, s, *take); err != nil {
			return fmt.Errorf("sort: %w", err)
		}
		return nil
	}

	field := names.AsSort
	given := 0
	for _, f := range []struct {
		on    bool
		field string
	}{{*race, names.AsRace}, {*member, names.AsMember}, {*part, names.AsPart}, {*world, names.AsWorld}} {
		if f.on {
			field = f.field
			given++
		}
	}
	if given > 1 {
		return errors.New("sort: give one of -race, -member, -part and -world")
	}
	values := flags.Args()
	if len(values) == 0 || *unset != (len(values) == 1) || field != names.AsRace && len(values) > 2 {
		return errors.New(`sort: want a name and what it is, as in: sort "Ember Hammer" weapon, or -clear and a name`)
	}
	book, err := s.Book(ctx, store.AllChapters)
	if err != nil {
		return fmt.Errorf("sort: %w", err)
	}
	id, err := find(book, values[0])
	if err != nil {
		return fmt.Errorf("sort: %w", err)
	}
	if *unset {
		if err := s.Unsort(ctx, field, id); err != nil {
			return fmt.Errorf("sort: %w", err)
		}
		fmt.Printf("no %s is stored for %s\n", field, book.Spelling(id))
		return nil
	}

	var sortings []names.Sorting
	for _, value := range values[1:] {
		o := names.Sorting{Name: id, Field: field, Value: value, By: names.ByPerson}
		switch field {
		case names.AsSort:
			if sorts := names.Sorts[book.Kind(id)]; !slices.Contains(sorts, value) {
				return fmt.Errorf("sort: a %s has no sort %q, only %s", book.Kind(id), value, strings.Join(sorts, ", "))
			}
		case names.AsRace:
			o.From, o.Value = *from, strings.ToLower(value)
			if label, rest, ok := strings.Cut(o.Value, " "); ok && slices.Contains(raceLabels, label) {
				o.Label, o.Value = label, rest
			}
		case names.AsMember:
			o.From, o.Label = *from, *as
		case names.AsPart:
			part, err := findFaction(book, values[0])
			if err != nil {
				return fmt.Errorf("sort: %w", err)
			}
			whole, err := findFaction(book, value)
			if err != nil {
				return fmt.Errorf("sort: %w", err)
			}
			if slices.Equal(part.Names, whole.Names) {
				return fmt.Errorf("sort: %s and %s are one faction", values[0], value)
			}
			o.From, o.Label, o.Value = *from, *as, whole.Name
		case names.AsWorld:
			if _, err := findFaction(book, values[0]); err != nil {
				return fmt.Errorf("sort: %w", err)
			}
			if !slices.Contains(names.Worlds, value) {
				return fmt.Errorf("sort: no world %q, only %s", value, strings.Join(names.Worlds, ", "))
			}
		}
		sortings = append(sortings, o)
	}
	if err := s.Sort(ctx, sortings...); err != nil {
		return fmt.Errorf("sort: %w", err)
	}
	fmt.Printf("stored: %s, %s %s\n", book.Spelling(id), field, strings.Join(values[1:], ", "))
	return nil
}

// findFaction returns the faction that a person means by text.
func findFaction(book *names.Book, text string) (names.Entity, error) {
	found := book.Find(text)
	entities, _ := book.Entities(store.AllChapters)
	for _, e := range entities {
		if e.Kind == "faction" && slices.ContainsFunc(e.Names, func(id names.Name) bool { return slices.Contains(found, id) }) {
			return e, nil
		}
	}
	return names.Entity{}, fmt.Errorf("no chapter lists a faction %q", text)
}

// takeSortings stores what a directory of the export command holds.
func takeSortings(ctx context.Context, s *library.Library, dir string) error {
	sortings, err := site.Sortings(dir)
	if err != nil {
		return err
	}
	if len(sortings) == 0 {
		return fmt.Errorf("%s holds no sorts", dir)
	}
	if err := s.Sort(ctx, sortings...); err != nil {
		return err
	}
	fmt.Printf("took over %d sorts, races and factions from %s\n", len(sortings), dir)
	return nil
}

// keepsSortings returns an error if an export to dir would lose all the sorts
// there, because the database has none.
func keepsSortings(ctx context.Context, s *library.Library, dir string) error {
	have, err := s.Sortings(ctx)
	if err != nil || len(have) > 0 {
		return err
	}
	there, err := site.Sortings(dir)
	if err == nil && len(there) > 0 {
		err = fmt.Errorf("%s holds %d sorts, races and factions that the database lacks: take them over with the command sort -take %s", dir, len(there), dir)
	}
	return err
}
