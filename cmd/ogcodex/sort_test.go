package main

import (
	"path/filepath"
	"strings"
	"testing"

	"overgeared-codex/internal/names"
)

func TestSort(t *testing.T) {
	db := buildBook(t, map[int][]string{1: {"Maren"}, 2: {"Pale Nova"}})
	run := func(args ...string) error { return runSort(t.Context(), append([]string{"-db", db}, args...)) }
	for _, args := range [][]string{{"Maren"}, {"Maren", "weapon"}, {"Nobody", "weapon"}, {"-clear", "-race", "Maren", "elf"},
		{"-race", "-member", "Maren", "elf"}, {"-member", "Maren", "One", "Two"}, {"-take", t.TempDir()}, {"-part", "Maren", "Pale Nova"}, {"-part", "-race", "Maren", "elf"}, {"-world", "Maren", "earth"}} {
		if err := run(args...); err == nil {
			t.Errorf("%v: got no error", args)
		}
	}
	for _, args := range [][]string{{"-race", "-from", "2", "Maren", "half Giant", "elf/wood elf"}, {"-member", "-as", "9th", "Pale Nova", "Night Wardens"}} {
		if err := run(args...); err != nil {
			t.Fatal(err)
		}
	}
	s, _ := openBook(t, db)
	maren := names.Of("Maren", "character")
	want := []names.Sorting{
		{Name: maren, Field: names.AsRace, Value: "elf/wood elf", From: 2, By: names.ByPerson},
		{Name: maren, Field: names.AsRace, Value: "giant", Label: "half", From: 2, By: names.ByPerson},
		{Name: names.Of("Pale Nova", "character"), Field: names.AsMember, Value: "Night Wardens", Label: "9th", By: names.ByPerson},
	}
	got, err := s.Sortings(t.Context())
	if err != nil || len(got) != len(want) {
		t.Fatalf("got %+v, %v; want %+v", got, err, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("got %+v, want %+v", got[i], want[i])
		}
	}

	// Another database takes them over from the exported files, and does not
	// write over them before that.
	site := filepath.Join(t.TempDir(), "site-data")
	export := func(db string) error { return runExport(t.Context(), []string{"-db", db, "-upto", "2", "-out", site}) }
	if err := export(db); err != nil {
		t.Fatal(err)
	}
	other := buildBook(t, map[int][]string{1: {"Maren"}, 2: {"Pale Nova"}})
	if err := export(other); err == nil || !strings.Contains(err.Error(), "sort -take") {
		t.Errorf("got %v, want an error that names the command", err)
	}
	if err := runSort(t.Context(), []string{"-db", other, "-take", site}); err != nil {
		t.Fatal(err)
	}
	if err := export(other); err != nil {
		t.Error(err)
	}
	if err := run("-clear", "-race", "Maren"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Sortings(t.Context()); len(got) != 1 || got[0].Field != names.AsMember {
		t.Errorf("got %+v after the race was taken back", got)
	}
}
