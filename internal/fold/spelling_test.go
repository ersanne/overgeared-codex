package fold

import (
	"testing"

	"overgeared-codex/internal/codex"
	"overgeared-codex/internal/novel"
)

func TestRating(t *testing.T) {
	for value, want := range map[string]string{
		"legendary":                "Legendary",
		"Legendary (transcendent)": "Legendary (Transcendent)",
		"myth rated":               "Myth",
		"unique-grade":             "Unique",
		"S-grade":                  "S",
		"SS-":                      "SS-",
		"Grade A":                  "A",
		"rare to epic":             "Rare to Epic",
		"???":                      "???",
		"higher than legendary":    "higher than Legendary",
	} {
		if got := Rating(value); got != want {
			t.Errorf("%q: got %q, want %q", value, got, want)
		}
	}
}

func TestOneWordForAnAttribute(t *testing.T) {
	say := func(id int64, chapter int, attribute, value string) codex.Event {
		return codex.Event{ID: id, Chapter: chapter, SubjectID: 1, Event: novel.Event{Type: "stat", Subject: "Ember Hammer", Time: "now", Source: "system",
			Values: []novel.Value{{Attribute: attribute, Value: value, Kind: novel.Absolute}}}}
	}
	s := Of(0, []codex.Event{say(1, 1, "critical hit rate", "5%"), say(2, 9, "critical chance", "7%")}, map[int64]int{1: 0})
	if len(s.Stats) != 1 || s.Stats[0].Value.Value != "7%" || len(s.Stats[0].History) != 2 {
		t.Errorf("got %+v, want one attribute with two statements", s.Stats)
	}
}
