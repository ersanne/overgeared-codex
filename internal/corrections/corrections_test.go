package corrections

import (
	"testing"

	"overgeared-codex/internal/novel"
)

func stat(subject, evidence, value string) novel.Event {
	return novel.Event{Type: "stat", Subject: subject, Evidence: evidence, Source: "system", Time: "now",
		Values: []novel.Value{{Attribute: "level", Value: value, Kind: novel.Absolute}}}
}

func result(events ...novel.Event) novel.Extraction {
	x := novel.Extraction{Chapter: 7}
	for _, name := range []string{"Maran", "Old Tobben"} {
		x.Entities = append(x.Entities, novel.CheckedEntity{Entity: novel.Entity{Name: name, Named: true, Kind: "character"}})
	}
	for _, e := range events {
		x.Events = append(x.Events, novel.CheckedEvent{Event: e, Problems: []string{"a problem"}})
	}
	return x
}

func TestApply(t *testing.T) {
	was := stat("Maran", "[Level 4]", "4")
	now := stat("Maran", "[Level 4]", "14")
	other := stat("Old Tobben", "He was level 9.", "9")
	missing := stat("Old Tobben", "Level 10 at last.", "10")
	x := result(was, other)
	renamed := novel.Entity{Name: "Maren", Named: true, Kind: "character"}
	a := Apply(x, Chapter{Chapter: 7,
		Events:   []EventFix{{Now: &missing}, {Was: &was, Now: &now}, {Was: &other}},
		Entities: []EntityFix{{Was: &x.Entities[0].Entity, Now: &renamed}},
	})
	if len(a.Events) != 3 || len(a.StaleEvents)+len(a.StaleEntities)+a.Settled != 0 {
		t.Fatalf("got %d events, %v and %v stale", len(a.Events), a.StaleEvents, a.StaleEntities)
	}
	// The event follows the corrected name of its subject.
	if e := a.Events[0]; e.Subject != "Maren" || e.Values[0].Value != "14" || !e.Corrected || len(e.Problems) > 0 {
		t.Errorf("the changed event is %+v", e)
	}
	if !a.Events[1].Dropped || !a.Events[2].Added {
		t.Errorf("got %+v and %+v, want one dropped and one added", a.Events[1], a.Events[2])
	}
	if x.Events[0].Subject != "Maran" || x.Entities[0].Name != "Maran" {
		t.Error("the result itself was changed")
	}
}

func TestRenameLeavesTheOtherOfThatName(t *testing.T) {
	was := stat("Maran", "[Level 4]", "4")
	touched, added := stat("Maran", "[Level 4]", "14"), stat("Maran", "[Level 2]", "2")
	x := result(was)
	maren, maran := x.Entities[0].Entity, x.Entities[0].Entity
	maren.Name = "Maren"
	rename := EntityFix{Was: &x.Entities[0].Entity, Now: &maren}
	events := []EventFix{{Was: &was, Now: &touched}, {Now: &added}}
	for _, tt := range []struct {
		name     string
		entities []EntityFix
		want     [2]string
	}{
		{"one entity", []EntityFix{rename}, [2]string{"Maren", "Maren"}},
		{"another one has the old name", []EntityFix{rename, {Now: &maran}}, [2]string{"Maren", "Maran"}},
	} {
		a := Apply(x, Chapter{Chapter: 7, Events: events, Entities: tt.entities})
		if got := [2]string{a.Events[0].Subject, a.Events[1].Subject}; got != tt.want {
			t.Errorf("%s: got the subjects %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestApplyToAnotherExtraction(t *testing.T) {
	was, now := stat("Maran", "[Level 4]", "4"), stat("Maran", "[Level 4]", "14")
	fix := Chapter{Chapter: 7, Events: []EventFix{{Was: &was, Now: &now}}}
	for _, tt := range []struct {
		name             string
		x                novel.Extraction
		applied, settled int
		stale            int
	}{
		{"quoted at greater length", result(stat("Maran", "The window said: [Level 4]", "4")), 1, 0, 0},
		{"another value from the same quote", result(stat("Maran", "[Level 4]", "5")), 1, 0, 0},
		{"right this time", result(now), 1, 0, 0},
		{"gone", result(stat("Old Tobben", "[Level 4]", "4")), 0, 0, 1},
		{"two that fit as well", result(stat("Maran", "one", "4"), stat("Maran", "two", "4")), 0, 0, 1},
	} {
		a := Apply(tt.x, fix)
		applied := 0
		for _, k := range a.EventFix {
			if k >= 0 {
				applied++
			}
		}
		if applied != tt.applied || a.Settled != tt.settled || len(a.StaleEvents) != tt.stale {
			t.Errorf("%s: got %d applied, %d settled, %d stale; want %d, %d, %d", tt.name, applied, a.Settled, len(a.StaleEvents), tt.applied, tt.settled, tt.stale)
		}
	}
	// What was taken out is not there any more, and what was added is.
	added := stat("Maran", "[Level 9]", "9")
	a := Apply(result(added), Chapter{Events: []EventFix{{Was: &was}, {Now: &added}}})
	if a.Settled != 2 || len(a.Events) != 1 {
		t.Errorf("got %d settled and %d events, want 2 and 1", a.Settled, len(a.Events))
	}
}

func TestFiles(t *testing.T) {
	d := Dir(t.TempDir())
	was := stat("Maren", "[Level 4]", "4")
	if err := d.Save(Chapter{Chapter: 12, Events: []EventFix{{Was: &was, Note: "invented"}}}); err != nil {
		t.Fatal(err)
	}
	if c, err := d.Load(12); err != nil || len(c.Events) != 1 || c.Events[0].Now != nil || c.Events[0].Note != "invented" {
		t.Errorf("got %+v, %v", c, err)
	}
	if err := d.SaveNames(Names{}); err != nil {
		t.Fatal(err)
	}
	if numbers, err := d.Chapters(); err != nil || len(numbers) != 1 || numbers[0] != 12 {
		t.Errorf("got chapters %v, %v; want 12", numbers, err)
	}
	// A chapter without corrections has no file.
	for range 2 {
		if err := d.Save(Chapter{Chapter: 12}); err != nil {
			t.Fatal(err)
		}
	}
	if numbers, _ := d.Chapters(); len(numbers) != 0 {
		t.Errorf("got chapters %v, want none", numbers)
	}
}

func TestApplyFindsRight(t *testing.T) {
	flagged := result(stat("Maran", "[Level 4]", "4"))
	event := flagged.Events[0].Event
	a := Apply(flagged, Chapter{Events: []EventFix{{Was: &event, Now: &event}}})
	if e := a.Events[0]; e.Corrected || len(e.Problems) > 0 || !same(e.Event, event) {
		t.Errorf("got %+v", e)
	}
	if a.EventFix[0] != 0 {
		t.Error("the correction does not count as in use")
	}
}

func TestKept(t *testing.T) {
	was, now := novel.Event{Summary: "Maren lifts the hammer."}, novel.Event{Summary: "Maren drops the hammer."}
	name := novel.Entity{Name: "Maren"}
	for i, c := range []struct {
		Correction
		want bool
	}{
		{Correction{WasEvent: &was, NowEvent: &was}, true},
		{Correction{WasEvent: &was, NowEvent: &now}, false},
		{Correction{WasEvent: &was}, false},
		{Correction{NowEvent: &now}, false},
		{Correction{WasEntity: &name, NowEntity: &name}, true},
		{Correction{WasEntity: &name, NowEntity: &name, Is: "Mare"}, false},
	} {
		if got := c.Kept(); got != c.want {
			t.Errorf("%d: got %v", i, got)
		}
	}
}
