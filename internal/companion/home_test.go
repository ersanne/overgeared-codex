package companion

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"overgeared-codex/internal/names"
	"overgeared-codex/internal/novel"
	"overgeared-codex/internal/store"
)

// loaded returns the view of the last of the chapters.
func loaded(t *testing.T, chapters []novel.Extraction, decisions ...names.Decision) *view {
	t.Helper()
	ctx := context.Background()
	s, err := store.Create(ctx, filepath.Join(t.TempDir(), "codex.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.Build(ctx, store.Origin{}, chapters); err != nil {
		t.Fatal(err)
	}
	for _, d := range decisions {
		if err := s.Decide(ctx, d); err != nil {
			t.Fatal(err)
		}
	}
	v := &view{Upto: len(chapters)}
	if v.known, err = (&Server{Source: s}).known(ctx, v.Upto); err != nil {
		t.Fatal(err)
	}
	return v
}

// chapter is one in which Osric, Pell and the two things are listed.
func chapter(n int, events ...novel.CheckedEvent) novel.Extraction {
	return novel.Extraction{Chapter: n, Events: events, Entities: []novel.CheckedEntity{
		entity("Osric", "character"), entity("Pell", "character"),
		entity("Tin Lantern", "item", "Old Blinker"), entity("Salt Cloak", "item"),
	}}
}

func level(subject, value, summary string) novel.CheckedEvent {
	return event("stat", subject, "", summary, novel.Value{Attribute: "level", Value: value, Kind: "absolute"})
}

// changes returns the summaries of what changed from a chapter on, without the
// new names, the earliest first.
func changes(v *view, from int) []string {
	var summaries []string
	for _, c := range v.changed(from, v.Upto, 14) {
		if c.Kind != newName {
			summaries = append(summaries, c.Summary)
		}
	}
	slices.Reverse(summaries)
	return summaries
}

func check(t *testing.T, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestChangedLevels(t *testing.T) {
	v := loaded(t, []novel.Extraction{
		chapter(1, level("Osric", "5", "first 5")),
		chapter(2, level("Osric", "5", "5 again")),
		chapter(3, level("Osric", "6", "first 6"), level("Osric", "6", "6 twice")),
		chapter(4, level("Osric", "7", "passed 7"), level("Osric", "8", "ends at 8")),
		// A chapter that ends at the level it started from changes nothing.
		chapter(5, level("Osric", "9", "up"), level("Osric", "8", "back")),
		chapter(6, level("Osric", "5", "down to 5")),
	})
	check(t, changes(v, 1), "first 5", "first 6", "ends at 8", "down to 5")
	check(t, changes(v, 2), "first 6", "ends at 8", "down to 5")
}

func TestChangedLinks(t *testing.T) {
	claim := event("item", "Pell", "Tin Lantern", "Pell is said to have the lantern.")
	claim.Source = "speech"
	passing := event("item", "Pell", "Salt Cloak", "Pell borrows the cloak.")
	passing.Temporary = "Masquerade"
	// The second chapter lists the lantern under another name of it.
	aliased := chapter(2, event("item", "Osric", "Old Blinker", "Osric raises the lantern."),
		event("item", "Osric", "Bent Spoon", "Osric bites the spoon."),
		event("item", "Osric", "Salt Cloak", "Osric dons the cloak."),
		event("item", "Pell", "Salt Cloak", "Pell keeps the cloak."), claim)
	aliased.Entities = append(aliased.Entities, entity("Old Blinker", "item"))
	v := loaded(t, []novel.Extraction{
		chapter(1, event("item", "Osric", "Tin Lantern", "Osric finds the lantern."),
			event("item", "Osric", "bent spoon", "Osric pockets a spoon."), passing),
		aliased,
		chapter(3, event("item", "Osric", "Salt Cloak", "Osric shakes the cloak."),
			event("status", "Osric", "", "Osric is cursed.")),
	}, names.Decision{Pair: names.NewPair(names.Of("Tin Lantern", "item"), names.Of("Old Blinker", "item")),
		Verdict: names.Same, From: 1, By: names.ByPerson})
	check(t, changes(v, 2), "Osric dons the cloak.", "Pell keeps the cloak.", "Pell is said to have the lantern.",
		"Osric is cursed.")
}

func TestTheSameFightIsListedOnce(t *testing.T) {
	one, other := &fightView{First: refView{Text: "Osric"}, Second: refView{Text: "Maren"}, Outcome: "won"}, &fightView{First: refView{Text: "Maren"}, Second: refView{Text: "Osric"}, Outcome: "won"}
	got := fought([]entryView{{Chapter: 2, Fight: one}, {Chapter: 3, Fight: other}, {Chapter: 4, Fight: one}, {Chapter: 5}, {Chapter: 6, Fight: one, Past: true}, {Chapter: 7, Fight: one}})
	if len(got) != 2 {
		t.Fatalf("got %d fights, want 2", len(got))
	}
	if got[0].Times != 3 || got[0].From != 2 || got[0].Chapter != 7 {
		t.Errorf("got %d times in chapters %d to %d", got[0].Times, got[0].From, got[0].Chapter)
	}
	if got[1].Times != 1 || got[1].From != 3 {
		t.Errorf("another end counts as the same fight: %+v", got[1])
	}
}
