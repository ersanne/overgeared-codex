package library

import (
	"path/filepath"
	"testing"

	"overgeared-codex/internal/codex"
	"overgeared-codex/internal/corpus"
	"overgeared-codex/internal/corrections"
	"overgeared-codex/internal/jsonfile"
	"overgeared-codex/internal/names"
	"overgeared-codex/internal/novel"
	"overgeared-codex/internal/store"
)

func character(name string, named bool) novel.CheckedEntity {
	return novel.CheckedEntity{Entity: novel.Entity{Name: name, Named: named, Kind: "character", Aliases: []string{}}}
}

func stat(subject, value string) novel.CheckedEvent {
	return novel.CheckedEvent{Event: novel.Event{Type: "stat", Subject: subject, Source: "system", Time: "now", Evidence: "[Level " + value + "]",
		Values: []novel.Value{{Attribute: "level", Value: value, Kind: novel.Absolute}}}}
}

// start writes two chapters and builds a database from them.
func start(t *testing.T) (*Library, store.Origin) {
	t.Helper()
	dir := t.TempDir()
	origin := store.Origin{Results: filepath.Join(dir, "results"), Corrections: filepath.Join(dir, "corrections")}
	for n, x := range map[int]novel.Extraction{
		1: {Entities: []novel.CheckedEntity{character("Maran", true), character("the old smith", false)}, Events: []novel.CheckedEvent{stat("Maran", "4"), stat("the old smith", "50")}},
		2: {Entities: []novel.CheckedEntity{character("Maren", true), character("Tobben", true)}, Events: []novel.CheckedEvent{stat("Maren", "5")}},
	} {
		x.Chapter = n
		if err := jsonfile.Write(corpus.Path(origin.Results, n), x); err != nil {
			t.Fatal(err)
		}
	}
	s, err := store.Create(t.Context(), filepath.Join(dir, "codex.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	build(t, s, origin)
	l, err := Of(t.Context(), s)
	if err != nil {
		t.Fatal(err)
	}
	return l, origin
}

func build(t *testing.T, s *store.Store, origin store.Origin) Built {
	t.Helper()
	_, built, err := Build(t.Context(), s, origin, []int{1, 2})
	if err != nil {
		t.Fatal(err)
	}
	return built
}

func read(t *testing.T, l *Library) *codex.Codex {
	t.Helper()
	c, err := l.Read(t.Context(), store.AllChapters)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// state returns the names and values that the database holds.
func state(t *testing.T, l *Library) (all []string) {
	c := read(t, l)
	for _, e := range c.Listed {
		all = append(all, e.Name+"/"+e.Is)
	}
	for _, e := range c.Events {
		all = append(all, e.Subject+" "+e.Values[0].Value)
	}
	return all
}

func check(t *testing.T, got []string, want ...string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Errorf("got %q, want %q", got, want)
			return
		}
	}
}

func TestCorrectionsLast(t *testing.T) {
	l, origin := start(t)
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	c := read(t, l)
	maran, smith := c.Listed[0], c.Listed[1]
	level := c.Events[0]

	fixed := maran.Entity
	fixed.Name = "Maren"
	must(l.CorrectEntity(ctx, maran.ID, &fixed, "", "", "a typing error"))
	must(l.CorrectEntity(ctx, smith.ID, &smith.Entity, "Tobben", "character", ""))
	// This one is corrected after the renaming, and twice.
	for _, value := range []string{"40", "14"} {
		now := stat("Maren", value).Event
		must(l.CorrectEvent(ctx, level.ID, &now, "a digit was lost"))
	}
	must(l.AddEvent(ctx, 1, stat("Maren", "15").Event, ""))
	must(l.CorrectEvent(ctx, c.Events[1].ID, nil, "a guess"))

	want := []string{"Maren/", "the old smith/Tobben", "Maren/", "Tobben/", "Maren 14", "Maren 15", "Maren 5"}
	check(t, state(t, l), want...)
	if entities, _ := read(t, l).Book().Entities(9); len(entities) != 2 {
		t.Errorf("got %d entities, want 2", len(entities))
	}
	if e, note, err := l.Event(level.ID); err != nil || note != "a digit was lost" || e.Values[0].Value != "14" {
		t.Errorf("got %+v with note %q, %v", e, note, err)
	}
	if _, _, err := l.Event(codex.EventIDs(novel.Extraction{Chapter: 1, Events: make([]novel.CheckedEvent, 9)})[8]); err != corrections.ErrGone {
		t.Errorf("got %v for an event that is not there, want %v", err, corrections.ErrGone)
	}

	// A build from the files gives the same, and the result is untouched.
	built := build(t, l.Store, origin)
	check(t, state(t, l), want...)
	if built.Applied != 5 || len(built.Stale) != 0 {
		t.Errorf("got %+v, want 5 applied", built)
	}

	// Taken back one by one, the corrections leave nothing.
	for {
		all, err := l.Corrections(9)
		must(err)
		if len(all) == 0 {
			break
		}
		last := all[len(all)-1]
		must(l.Undo(ctx, last.Chapter, last.Of, last.Number))
	}
	check(t, state(t, l), "Maran/", "the old smith/", "Maren/", "Tobben/", "Maran 4", "the old smith 50", "Maren 5")
	if numbers, err := corrections.Dir(origin.Corrections).Chapters(); err != nil || len(numbers) != 0 {
		t.Errorf("chapters %v still have corrections, %v", numbers, err)
	}
}

func TestNamesComeFromTheirFile(t *testing.T) {
	l, origin := start(t)
	ctx := t.Context()
	pair := names.NewPair(names.Of("Maran", "character"), names.Of("Maren", "character"))
	// Decisions that only the database holds, as of an older version, make the
	// file.
	if err := l.Store.Decide(ctx, names.Decision{Pair: pair, Verdict: names.Unsure, By: names.ByModel}); err != nil {
		t.Fatal(err)
	}
	if built := build(t, l.Store, origin); !built.Exported {
		t.Error("the decisions were not written to a file")
	}
	if err := l.Decide(ctx, names.Decision{Pair: pair, Verdict: names.Same, By: names.ByPerson}); err != nil {
		t.Fatal(err)
	}
	if err := l.Decide(ctx, names.Decision{Pair: pair, Verdict: names.Different, By: names.ByModel}); err != nil {
		t.Fatal(err)
	}
	if err := l.SetNarrator(ctx, names.Of("Maren", "character"), []int{2}); err != nil {
		t.Fatal(err)
	}

	mare := names.Filing{Name: names.Of("Maran", "character"), Kind: "monster"}
	for _, kind := range []string{"title", mare.Kind} {
		if err := l.SetKind(ctx, names.Filing{Name: mare.Name, Kind: kind}); err != nil {
			t.Fatal(err)
		}
	}

	armed := names.Sorting{Name: names.Of("Tobben", "character"), Field: names.AsRace, Value: "giant", From: 2, By: names.ByPerson}
	for _, o := range []names.Sorting{{Name: armed.Name, Field: armed.Field, Value: "elf", By: names.ByModel}, armed} {
		if err := l.Sort(ctx, o); err != nil {
			t.Fatal(err)
		}
	}

	// A database made from the files knows what the lost one did.
	s, err := store.Create(ctx, filepath.Join(t.TempDir(), "codex.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	build(t, s, origin)
	c, err := s.Read(ctx, store.AllChapters)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Decisions) != 1 || c.Decisions[0].Verdict != names.Same || len(c.Narrators) != 1 {
		t.Errorf("got %+v and %+v", c.Decisions, c.Narrators)
	}
	if len(c.Kinds) != 1 || c.Kinds[0] != mare {
		t.Errorf("got the kinds %+v, want only %+v", c.Kinds, mare)
	}
	if len(c.Sortings) != 1 || c.Sortings[0] != armed {
		t.Errorf("got the sortings %+v, want only %+v", c.Sortings, armed)
	}
	if err := l.Unsort(ctx, armed.Field, armed.Name); err != nil {
		t.Fatal(err)
	}
	if err := l.SetKind(ctx, names.Filing{Name: mare.Name}); err != nil {
		t.Fatal(err)
	}
	if err := l.Forget(ctx, pair); err != nil {
		t.Fatal(err)
	}
	build(t, s, origin)
	if c, _ := s.Read(ctx, store.AllChapters); len(c.Decisions)+len(c.Kinds)+len(c.Sortings) != 0 {
		t.Errorf("got %+v, %+v and %+v after they were taken back", c.Decisions, c.Kinds, c.Sortings)
	}
}

func TestDatabaseWithoutFiles(t *testing.T) {
	s, err := store.Create(t.Context(), filepath.Join(t.TempDir(), "codex.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	l, err := Of(t.Context(), s)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.AddEvent(t.Context(), 1, novel.Event{}, ""); err != ErrNoFiles {
		t.Errorf("got %v, want %v", err, ErrNoFiles)
	}
	d := names.Decision{Pair: names.NewPair(names.Of("Maren", "character"), names.Of("Mare", "character")), Verdict: names.Same, By: names.ByPerson}
	if err := l.Decide(t.Context(), d); err != nil {
		t.Error(err)
	}
}
