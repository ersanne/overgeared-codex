package site

import (
	"reflect"
	"slices"
	"testing"

	"overgeared-codex/internal/codex"
	"overgeared-codex/internal/novel"
)

func TestFacts(t *testing.T) {
	listed := func(id int64, name string, named bool, kind, description string) codex.Listed {
		return codex.Listed{ID: id, Chapter: codex.Chapter(id), Entity: novel.Entity{Name: name, Named: named, Kind: kind, Description: description}}
	}
	event := func(id int64, kind string, subject, object int64, change func(*codex.Event)) codex.Event {
		e := codex.Event{ID: id, Chapter: codex.Chapter(id), SubjectID: subject, ObjectID: object,
			Event: novel.Event{Type: kind, Subject: "Osric", Time: "now", Summary: "A sentence about it.", Evidence: "A quote."}}
		if object != 0 {
			e.Object = "Maren"
		}
		if change != nil {
			change(&e)
		}
		return e
	}
	values := func(texts ...string) func(*codex.Event) {
		return func(e *codex.Event) {
			for _, text := range texts {
				e.Values = append(e.Values, novel.Value{Attribute: "reward", Value: text, Kind: novel.Absolute})
			}
		}
	}
	c := &codex.Codex{
		Listed: []codex.Listed{
			listed(10001, "Osric", true, "character", "Waits at the gate."),
			listed(10002, "Maren", true, "character", "A smith who mends the bell of the tower, and a friend."),
			listed(10003, "a guard", false, "character", "A guard who sees Osric."),
			listed(10004, "a porter", false, "character", "A porter."),
			listed(20001, "Osric", true, "character", "A knight of the Vale, who fights for his sister."),
			listed(20002, "Maren", true, "character", "The one who opens the door."),
		},
		Events: []codex.Event{
			event(10001, "lore", 10001, 0, nil),
			event(10002, "affiliation", 10001, 10002, nil),
			event(10003, "affiliation", 10001, 10002, func(e *codex.Event) { e.Time = "hypothetical" }),
			event(10004, "status", 10003, 0, func(e *codex.Event) { e.Label = "asleep" }),
			event(20001, "stat", 20001, 0, values("40 silver", "the bell of the tower will ring again")),
			event(20002, "stat", 20001, 0, values("the bell of the tower will ring again")),
		},
	}
	before := len(c.Events[4].Values)
	got := facts(c, 2)

	var events []int64
	for _, e := range got.Events {
		events = append(events, e.ID)
		if e.Summary != "" || e.Evidence != "" {
			t.Errorf("event %d keeps its sentences", e.ID)
		}
	}
	if want := []int64{10002, 10004, 20001}; !slices.Equal(events, want) {
		t.Errorf("got the events %v, want %v", events, want)
	}
	if v := got.Events[2].Values; len(v) != 1 || v[0].Value != "40 silver" {
		t.Errorf("got the values %v", v)
	}
	lines := map[int64]string{}
	for _, l := range got.Listed {
		lines[l.ID] = l.Description
	}
	if want := map[int64]string{10001: "", 10002: "A smith who mends the bell of the tower", 10003: "", 20001: "A knight of the Vale", 20002: ""}; !reflect.DeepEqual(lines, want) {
		t.Errorf("got the lines %v, want %v", lines, want)
	}
	if again := facts(got, 2); !reflect.DeepEqual(again, got) {
		t.Error("doing it again changes something")
	}
	if c.Listed[0].Description == "" || c.Events[0].Summary == "" || len(c.Events[4].Values) != before {
		t.Error("the codex itself was changed")
	}
}

func TestLine(t *testing.T) {
	for in, want := range map[string]string{
		"A smith.":                              "A smith",
		"A smith, once a guard of the Vale":     "A smith, once a guard of the Vale",
		"A guard of the Vale, who sleeps.":      "A guard of the Vale",
		"The name by which the guards call him": "The name by which the guards call him",
		"Osric's first long and heavy and very old sword from the deep mines below the hills of the Vale": "",
	} {
		if got := line(in); got != want {
			t.Errorf("line(%q) = %q, want %q", in, got, want)
		}
	}
}
