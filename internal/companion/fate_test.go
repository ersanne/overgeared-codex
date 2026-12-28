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
		{[]string{"", "dead", "dead"}, 2},
		{[]string{"dead", "poisoned", "dead", "dead"}, 3},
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

// lease is what stands and falls: Osric leads the Lanterns, who hold the
// Salt Mill, and has a bell.
func lease(later ...novel.Extraction) []novel.Extraction {
	cast := append(slices.Clone(folk), entity("Salt Mill", "place"), entity("Tin Bell", "item"))
	all := []novel.Extraction{in(1, cast, binds("affiliation", "Osric", "Lanterns", "gains", "leader"), binds("item", "Osric", "Tin Bell", "gains", ""))}
	for _, x := range later {
		x.Entities = cast
		all = append(all, x)
	}
	return all
}

func TestTheEndOfAThing(t *testing.T) {
	gains := binds("item", "Pell", "Tin Bell", "gains", "")
	for _, c := range []struct {
		name  string
		thing string
		later []novel.Extraction
		word  string
		dead  int
	}{
		{"disbanded", "Lanterns", []novel.Extraction{in(2, nil, state("Lanterns", "disbanded", "now", "The Lanterns part."))}, "disbanded", 2},
		{"named afterwards", "Lanterns", []novel.Extraction{in(2, nil, state("Lanterns", "disbanded", "now", "The Lanterns part.")), in(3, nil, binds("affiliation", "Pell", "Lanterns", "has", "member"))}, "disbanded", 2},
		{"told later", "Lanterns", []novel.Extraction{in(2, nil, state("Lanterns", "destroyed", "past", "The Lanterns fell two months ago."))}, "destroyed", 2},
		{"there again", "Salt Mill", []novel.Extraction{in(2, nil, state("Salt Mill", "destroyed", "now", "The mill burns down.")), in(3, nil, state("Salt Mill", "restored", "now", "The mill turns again.")), in(4, nil, state("Salt Mill", "destroyed", "past", "The mill burnt down once."))}, "", 0},
		{"damaged", "Salt Mill", []novel.Extraction{in(2, nil, state("Salt Mill", "damaged", "now", "The mill loses its roof."))}, "", 0},
		{"planned", "Salt Mill", []novel.Extraction{in(2, nil, state("Salt Mill", "destroyed", "hypothetical", "The mill will burn."))}, "", 0},
		{"gained after its end", "Tin Bell", []novel.Extraction{in(2, nil, state("Tin Bell", "destroyed", "now", "The bell cracks.")), in(3, nil, gains)}, "", 0},
	} {
		v := loaded(t, lease(c.later...))
		if f := v.fate(entityNamed(t, v, c.thing)); f.Word != c.word || f.Dead != c.dead {
			t.Errorf("%s: got %q in chapter %d, want %q in %d", c.name, f.Word, f.Dead, c.word, c.dead)
		}
	}
}

func TestTiesToWhatIsNoMoreAreOver(t *testing.T) {
	v := loaded(t, lease(in(2, nil, state("Lanterns", "disbanded", "now", "The Lanterns part."), state("Tin Bell", "destroyed", "now", "The bell cracks."))))
	osric, lanterns, bell := entityNamed(t, v, "Osric"), entityNamed(t, v, "Lanterns"), entityNamed(t, v, "Tin Bell")
	if s := v.state(osric); len(s.Has) != 0 || len(s.Had) != 2 || s.Had[0].Links[0].Ended != "disbanded" || s.Had[1].Links[0].Ended != "destroyed" {
		t.Errorf("Osric has %+v and had %+v", s.Has, s.Had)
	}
	if len(v.sides(osric)) != 0 {
		t.Error("Osric is still on a side")
	}
	if s := v.state(bell); len(s.HeldBy) != 0 || len(s.HadBy) != 1 {
		t.Errorf("the bell is held by %+v and was held by %+v", s.HeldBy, s.HadBy)
	}
	if now := v.roster()[bell]; now.Holder.Text != "" {
		t.Errorf("the list gives the bell to %s", now.Holder.Text)
	}
	// The faction still tells who was in it at its end.
	if f := v.faction(lanterns); f.Members != 1 || !f.Fate.Gone() {
		t.Errorf("the faction has %d members, gone %t", f.Members, f.Fate.Gone())
	}
}

func TestTheDeadDoNotActByWhatIsToldOfThem(t *testing.T) {
	dies := state("Osric", "dead", "now", "Osric falls.")
	for _, c := range []struct {
		name string
		then []novel.Extraction
		acts int
	}{
		{"loses an office", []novel.Extraction{in(2, folk, binds("affiliation", "Osric", "Lanterns", "loses", "leader"))}, 0},
		{"the fight is told again", []novel.Extraction{in(2, folk, fight("Pell", "Osric")), in(3, folk, state("Osric", "dead", "past", "Osric fell to Pell."))}, 0},
		{"joins somebody", []novel.Extraction{in(2, folk, binds("affiliation", "Osric", "Lanterns", "gains", "member"))}, 2},
	} {
		v := loaded(t, append([]novel.Extraction{in(1, folk, dies)}, c.then...))
		if f := v.fate(entityNamed(t, v, "Osric")); f.Dead != 1 || f.Acts != c.acts {
			t.Errorf("%s: got dead in %d and acting in %d, want 1 and %d", c.name, f.Dead, f.Acts, c.acts)
		}
	}
}

func TestTheDeadLeaveTheirItems(t *testing.T) {
	dies := in(2, nil, state("Osric", "dead", "now", "Osric falls."))
	v := loaded(t, lease(dies))
	osric, bell := entityNamed(t, v, "Osric"), entityNamed(t, v, "Tin Bell")
	s := v.state(osric)
	if len(s.Has) != 1 || s.Has[0].Type != "affiliation" || len(s.Had) != 1 || s.Had[0].Links[0].Ended != untilTheEnd {
		t.Errorf("Osric has %+v and had %+v", s.Has, s.Had)
	}
	if s := v.state(bell); len(s.HeldBy) != 0 || len(s.HadBy) != 1 {
		t.Errorf("the bell is held by %+v and was held by %+v", s.HeldBy, s.HadBy)
	}
	if now := v.roster()[bell]; now.Holder.Text != "" {
		t.Errorf("the list gives the bell to %s", now.Holder.Text)
	}

	v = loaded(t, lease(dies, in(3, nil, binds("item", "Osric", "Tin Bell", "has", ""))))
	osric, bell = entityNamed(t, v, "Osric"), entityNamed(t, v, "Tin Bell")
	if s := v.state(osric); len(s.Has) != 2 {
		t.Errorf("a later chapter gives Osric the bell, but Osric has %+v", s.Has)
	}
	if now := v.roster()[bell]; now.Holder.Text != "Osric" {
		t.Errorf("the list gives the bell to %q", now.Holder.Text)
	}
}
