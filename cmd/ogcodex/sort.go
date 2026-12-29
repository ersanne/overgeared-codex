package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"overgeared-codex/internal/library"
	"overgeared-codex/internal/names"
	"overgeared-codex/internal/site"
	"overgeared-codex/internal/store"
)

// raceLabels are the words that can stand before a race.
var raceLabels = []string{"half", "former"}

// runSort stores what sort of thing a name is, of which race somebody is, to
// which faction they belong, what a place or a faction lies in or belongs to, or
// in which world it is.
func runSort(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("sort", flag.ExitOnError)
	data := flags.String("data", "data", "directory that holds the database")
	db := flags.String("db", "", "database to use (default DATA/codex.db)")
	race := flags.Bool("race", false, `say of which race somebody is, as in "half demon" or "elf/wood elf"`)
	member := flags.Bool("member", false, "say to which faction somebody belongs")
	part := flags.Bool("part", false, "say to what a place or a faction belongs, as knights do to a kingdom; several, each from its chapter on, as in \"12:Tide Court\" \"40:Vantry\" 60: with nothing from 60 on")
	in := flags.Bool("in", false, "say in what a place or a faction lies, as a building does in a city; several as with -part")
	world := flags.Bool("world", false, "say whether a faction is in the game or on earth")
	from := flags.Int("from", 0, "with -race, -member, -part or -in: chapter that states it (default: known from the start)")
	as := flags.String("as", "", `with -member: what somebody is there, as in 9th or "former 9th"; with -part or -in: former, if that is over`)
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
	}{{*race, names.AsRace}, {*member, names.AsMember}, {*part, names.AsPart}, {*in, names.AsIn}, {*world, names.AsWorld}} {
		if f.on {
			field = f.field
			given++
		}
	}
	if given > 1 {
		return errors.New("sort: give one of -race, -member, -part, -in and -world")
	}
	values := flags.Args()
	if len(values) == 0 || *unset != (len(values) == 1) || field != names.AsRace && !names.IsLink(field) && len(values) > 2 {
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
	if names.IsLink(field) {
		if sortings, err = linkSortings(book, field, id, values[1:], *from, *as); err != nil {
			return fmt.Errorf("sort: %w", err)
		}
		values = values[:1]
	}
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
	stored := flags.Args()[1:]
	fmt.Printf("stored: %s, %s %s\n", book.Spelling(id), field, strings.Join(stored, ", "))
	return nil
}

// fromChapter fits a value that holds from a chapter on.
var fromChapter = regexp.MustCompile(`^(\d+):\s*(.*)$`)

// linkSortings returns the statements about what a place or a faction is inside
// of. Each value names one thing, after the chapter from which on it holds if
// there are several, and a chapter alone ends the one before it.
func linkSortings(book *names.Book, field string, id names.Name, values []string, from int, as string) ([]names.Sorting, error) {
	if as != "" && as != "former" {
		return nil, errors.New("-as says only former of what something lies in or belongs to")
	}
	entities, _ := book.Entities(store.AllChapters)
	at := slices.IndexFunc(entities, func(e names.Entity) bool { return names.Links(e.Kind) && slices.Contains(e.Names, id) })
	if at < 0 {
		return nil, fmt.Errorf("%s is no place or faction", book.Spelling(id))
	}
	inner := entities[at]
	var sortings []names.Sorting
	var outer names.Entity
	for i, value := range values {
		over := as != ""
		if m := fromChapter.FindStringSubmatch(value); m != nil {
			if from != 0 || over {
				return nil, errors.New("give the chapters before the names or with -from and -as, not both")
			}
			chapter, err := strconv.Atoi(m[1])
			if err != nil {
				return nil, err
			}
			if i > 0 && chapter <= sortings[i-1].From {
				return nil, fmt.Errorf("chapter %d does not come after chapter %d", chapter, sortings[i-1].From)
			}
			s, err := linkSorting(book, entities, field, inner, &outer, m[2], chapter, m[2] == "")
			if err != nil {
				return nil, err
			}
			if s.Former() && i > 0 {
				s.Value, s.ValueFamily = sortings[i-1].Value, sortings[i-1].ValueFamily
			}
			sortings = append(sortings, s)
			continue
		}
		if len(values) > 1 {
			return nil, fmt.Errorf("say from which chapter on %q holds, as in 12:%s", value, value)
		}
		s, err := linkSorting(book, entities, field, inner, &outer, value, from, over)
		if err != nil {
			return nil, err
		}
		sortings = append(sortings, s)
	}
	for i := range sortings {
		sortings[i].Name = id
	}
	return sortings, nil
}

// linkSorting returns one statement of linkSortings. Without a text it is about
// outer, the one that the statement before named.
func linkSorting(book *names.Book, entities []names.Entity, field string, inner names.Entity, outer *names.Entity, text string, from int, over bool) (names.Sorting, error) {
	if text != "" {
		var err error
		if *outer, err = findLinked(book, entities, text); err != nil {
			return names.Sorting{}, err
		}
	} else if len(outer.Names) == 0 {
		return names.Sorting{}, errors.New("a chapter without a name ends the one before it, and there is none")
	}
	s := book.Linked(field, inner, *outer, from, over)
	if !over && book.Circular(field, inner.Names[0], outer.Names[0], from) {
		return s, fmt.Errorf("%s is %s already, or inside of it", outer.Name, inner.Name)
	}
	return s, nil
}

// findLinked returns the place or faction that a person means by text.
func findLinked(book *names.Book, entities []names.Entity, text string) (names.Entity, error) {
	found := book.Find(text)
	var fit []names.Entity
	for _, e := range entities {
		if names.Links(e.Kind) && slices.ContainsFunc(e.Names, func(id names.Name) bool { return slices.Contains(found, id) }) {
			fit = append(fit, e)
		}
	}
	switch len(fit) {
	case 0:
		return names.Entity{}, fmt.Errorf("no chapter lists a place or faction %q", text)
	case 1:
		return fit[0], nil
	}
	return names.Entity{}, fmt.Errorf("%q names several things: add the kind in brackets, as in %q", text, text+" (place)")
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
