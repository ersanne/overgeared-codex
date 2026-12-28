package codex

import (
	"testing"

	"overgeared-codex/internal/novel"
)

// Where a quest and a skill share a name, the type of the event tells which of
// them it means.
func TestNumberNamesakes(t *testing.T) {
	x := novel.Extraction{Chapter: 3}
	for _, e := range []novel.Entity{{Name: "Maran", Kind: "character"}, {Name: "Tide Oath", Kind: "quest"}, {Name: "Tide Oath", Kind: "skill"}} {
		x.Entities = append(x.Entities, novel.CheckedEntity{Entity: e})
	}
	for _, e := range []novel.Event{
		{Type: "skill", Subject: "Maran", Object: "Tide Oath"},
		{Type: "quest", Subject: "Maran", Object: "Tide Oath"},
		{Type: "skill", Subject: "Tide Oath"},
		{Type: "lore", Subject: "Tide Oath"},
		{Type: "skill", Subject: "Maran", Object: "Ebb"},
	} {
		x.Events = append(x.Events, novel.CheckedEvent{Event: e})
	}
	listed, events := Number(x)
	quest, skill := listed[1].ID, listed[2].ID
	if events[0].ObjectID != skill || events[1].ObjectID != quest || events[2].SubjectID != skill || events[3].SubjectID != quest || events[4].ObjectID != 0 {
		t.Errorf("quest %d, skill %d, events %+v", quest, skill, events)
	}
}
