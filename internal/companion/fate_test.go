package companion

import (
	"slices"
	"testing"

	"overgeared-codex/internal/novel"
)

// state is an event that gives somebody a state.
func state(who, label, time, summary string) novel.CheckedEvent {
	e := event("status", who, "", summary)
	e.Label, e.Time = label, time
	return e
}

var folk = []novel.CheckedEntity{entity("Osric", "character"), entity("Pell", "character"), entity("Wat", "character"), entity("Lanterns", "faction")}

func TestTheLastStateDecidesWhoIsDead(t *testing.T) {
	for _, c := range []struct {
		labels []string
		dead   int
	}{
		{[]string{"", "dead"}, 2},
		{[]string{"", "Turned to ash"}, 2},
		{[]string{"extinguished", "alive again"}, 0},
		{[]string{"destroyed", "poisoned"}, 1},
		{[]string{"", "arm destroyed"}, 0},
	} {
		var chapters []novel.Extraction
		for i, label := range c.labels {
			chapters = append(chapters, in(i+1, folk, state("Osric", label, "now", "Osric changes.")))
		}
		v := loaded(t, chapters)
		if f := v.fate(entityNamed(t, v, "Osric")); f.Dead != c.dead {
			t.Errorf("%v: got chapter %d, want %d", c.labels, f.Dead, c.dead)
		}
	}
}

// Who died before the chapters is dead, and not since the chapter that tells
// of it.
func TestADeathFromBeforeTheStory(t *testing.T) {
	fights := fight("Pell", "Osric")
	for _, c := range []struct {
		name     string
		chapters []novel.Extraction
		dead     int
		before   bool
		when     string
	}{
		{"told as past", []novel.Extraction{in(1, folk), in(2, folk, state("Osric", "dead", "past", "Osric fell at the ford.")), in(3, folk, state("Osric", "dead", "past", "His son did it."))}, 2, true, "in the past, told in"},
		{"told with the years", []novel.Extraction{in(1, folk, state("Osric", "dead", "now", "Osric died seven years ago."))}, 1, true, "seven years before"},
		{"the years come later", []novel.Extraction{in(1, folk, state("Osric", "dead", "now", "Osric died of old age.")), in(2, folk, state("Osric", "dead", "now", "Osric died over 100 years ago."))}, 2, true, "over 100 years before"},
		{"dead when first met", []novel.Extraction{in(1, folk, state("Osric", "dead", "now", "Osric is dead."))}, 1, true, "in the past, told in"},
		{"dies in a fight", []novel.Extraction{in(1, folk, fights), in(2, folk, state("Osric", "dead", "now", "Osric is dead."))}, 2, false, "as of"},
		{"dies unseen", []novel.Extraction{in(1, folk, state("Osric", "dead", "now", "Osric is cut down."))}, 1, false, "as of"},
		{"looked back at later", []novel.Extraction{in(1, folk, state("Osric", "dead", "now", "Osric is cut down.")), in(2, folk, state("Osric", "dead", "past", "Osric died at the gate."))}, 1, false, "as of"},
		{"an earlier life of somebody who is around", []novel.Extraction{in(1, folk, fights), in(2, folk, state("Osric", "dead", "past", "Osric died once."))}, 0, false, "as of"},
	} {
		v := loaded(t, c.chapters)
		f := v.fate(entityNamed(t, v, "Osric"))
		if f.Dead != c.dead || f.Before != c.before || f.When() != c.when {
			t.Errorf("%s: got chapter %d, before %t, %q", c.name, f.Dead, f.Before, f.When())
		}
	}
}

// Who rises from an old death and falls again has both.
func TestARiserKeepsTheOldDeath(t *testing.T) {
	v := loaded(t, []novel.Extraction{in(1, folk, state("Osric", "dead", "past", "Osric fell at the ford.")),
		in(2, folk, state("Osric", "undead", "now", "Osric rises.")), in(3, folk, state("Osric", "dead", "now", "Osric turns to ash."))})
	if f := v.fate(entityNamed(t, v, "Osric")); f.Told != 1 || f.Dead != 3 || f.Before {
		t.Errorf("got %+v", f)
	}
}

func TestTheChronicleMarksWhatIsPast(t *testing.T) {
	joined := binds("affiliation", "Wat", "Lanterns", "gains", "member")
	joined.Time = "past"
	v := loaded(t, []novel.Extraction{
		in(1, folk, fight("Pell", "Wat"), joined),
		in(2, folk, state("Osric", "dead", "past", "Osric fell at the ford."), state("Wat", "dead", "now", "Wat dies.")),
		in(3, folk, state("Osric", "dead", "past", "His son did it.")),
	})
	var past, main []string
	for _, e := range v.entries() {
		if e.Past {
			past = append(past, e.Subject.Text+" "+e.Word)
		}
		if e.Main() {
			main = append(main, e.Subject.Text+" "+e.Word)
		}
	}
	if want := []string{"Wat new tie", "Osric dead"}; !slices.Equal(past, want) {
		t.Errorf("past: got %q, want %q", past, want)
	}
	if want := []string{"Pell ", "Wat dead"}; !slices.Equal(main, want) {
		t.Errorf("main: got %q, want %q", main, want)
	}
	for _, c := range v.changed(2, 3, 14) {
		if c.Subject.Text == "Osric" {
			t.Errorf("chapter %d changed %q", c.Chapter, c.Summary)
		}
	}
}
