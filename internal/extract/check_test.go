package extract

import (
	"reflect"
	"testing"

	"overgeared-codex/internal/novel"
)

const checkedChapter = `Maren raised the Ember Hammer.

[Your level has risen.]

[Your level has risen.]

[Strength +2]

[The durability of the Ember Hammer has decreased by 3.]

[Once durability drops below 10, attack power will increase by 5%.]

[You have learned how to make the Frost Blade.]

Maren pulled the Frost Blade Production Method out of her bag and counted her three potions.

'I am at level 14 now,' Maren thought.

"Ember Strike!" The ore golem fell apart. Old Tobben had fought in the Ashen War.

The Ember Hammer was rated rare. Ember Strike cost her 20 mana.`

var checkedEntities = []novel.Entity{
	{Name: "Maren", Named: true, Kind: "character", Aliases: []string{"Old Tobben"}},
	{Name: "Old Tobben", Named: true, Kind: "character"},
	{Name: "Ember Hammer", Named: true, Kind: "item"},
	{Name: "Frost Blade", Named: true, Kind: "item"},
	{Name: "Frost Blade Production Method", Named: true, Kind: "item"},
	{Name: "potions", Kind: "item"},
	{Name: "Ember Strike", Named: true, Kind: "skill"},
	{Name: "ore golem", Kind: "monster"},
	{Name: "Ashen War", Named: true, Kind: "place"},
	{Name: "Ember Hammer", Named: true, Kind: "item"},
}

func TestCheckEntities(t *testing.T) {
	entities, _ := check(novel.Output{Entities: checkedEntities}, checkedChapter)
	for i, e := range entities {
		var want []string
		switch i {
		case 0:
			want = []string{`alias "Old Tobben" is another entity`}
		case len(entities) - 1:
			want = []string{"name listed twice"}
		}
		if !reflect.DeepEqual(e.Problems, want) {
			t.Errorf("%s: got %q, want %q", e.Name, e.Problems, want)
		}
	}
}

func TestCheckEvents(t *testing.T) {
	value := func(attribute, value, kind string) []novel.Value {
		return []novel.Value{{Attribute: attribute, Value: value, Kind: kind}}
	}
	won := value("outcome", "won", "absolute")
	tests := []struct {
		name  string
		event novel.Event
		want  []string
	}{
		{
			name:  "a level-up without a number is a step",
			event: novel.Event{Type: "stat", Subject: "Maren", Source: "system", Values: append(value("level", "+1", "change"), value("level", "+1", "change")...), Evidence: "[Your level has risen.] [Your level has risen.]"},
		},
		{
			name:  "a level-up for each message",
			event: novel.Event{Type: "stat", Subject: "Maren", Source: "system", Values: value("level", "+1", "change"), Evidence: "[Your level has risen.] [Your level has risen.]"},
			want:  []string{"level-up without a level value"},
		},
		{
			name:  "a stat states a number",
			event: novel.Event{Type: "stat", Subject: "Maren", Source: "system", Evidence: "[Strength +2]"},
			want:  []string{"stat without values"},
		},
		{
			name:  "a value stands in the quote",
			event: novel.Event{Type: "stat", Subject: "Maren", Source: "system", Values: value("strength", "+3", "change"), Evidence: "[Strength +2]"},
			want:  []string{`value "+3" not in evidence`},
		},
		{
			name:  "a reduction in words carries a minus sign",
			event: novel.Event{Type: "stat", Subject: "Ember Hammer", Source: "system", Values: value("durability", "-3", "change"), Evidence: "[The durability of the Ember Hammer has decreased by 3.]"},
		},
		{
			name:  "a reduction without a minus sign",
			event: novel.Event{Type: "stat", Subject: "Ember Hammer", Source: "system", Values: value("durability", "3", "change"), Evidence: "[The durability of the Ember Hammer has decreased by 3.]"},
			want:  []string{`reduction "3" without a minus sign`},
		},
		{
			name:  "an attribute that names the reduction",
			event: novel.Event{Type: "stat", Subject: "Ember Hammer", Source: "system", Values: value("durability loss", "3", "change"), Evidence: "[The durability of the Ember Hammer has decreased by 3.]"},
		},
		{
			name:  "a gain past a threshold is no reduction",
			event: novel.Event{Type: "stat", Subject: "Ember Hammer", Source: "system", Values: value("attack power", "5%", "change"), Evidence: "[Once durability drops below 10, attack power will increase by 5%.]"},
		},
		{
			name:  "knowing how to make an item is not having it",
			event: novel.Event{Type: "item", Subject: "Maren", Object: "Frost Blade", Source: "system", Time: "now", Evidence: "[You have learned how to make the Frost Blade.]"},
			want:  []string{"item link on a quote about how the item is made"},
		},
		{
			name:  "a written method is an item",
			event: novel.Event{Type: "item", Subject: "Maren", Object: "Frost Blade Production Method", Source: "narration", Time: "now", Evidence: "Maren pulled the Frost Blade Production Method out of her bag"},
		},
		{
			name:  "a link says how many",
			event: novel.Event{Type: "item", Subject: "Maren", Object: "potions", Source: "narration", Values: value("quantity", "3", "absolute"), Evidence: "counted her three potions"},
		},
		{
			name:  "a link does not measure its object",
			event: novel.Event{Type: "item", Subject: "Maren", Object: "Ember Hammer", Source: "narration", Values: value("rating", "rare", "absolute"), Evidence: "The Ember Hammer was rated rare."},
			want:  []string{`value "rating" on a link measures the item, not the subject`},
		},
		{
			name:  "a thought in quotation marks is speech",
			event: novel.Event{Type: "stat", Subject: "Maren", Source: "narration", Values: value("level", "14", "absolute"), Evidence: "'I am at level 14 now,'"},
			want:  []string{"quoted words filed as narration"},
		},
		{
			name:  "narration around a quote",
			event: novel.Event{Type: "skill", Subject: "Maren", Object: "Ember Strike", Source: "narration", Evidence: `"Ember Strike!" The ore golem fell apart.`},
		},
		{
			name:  "a fight has an opponent",
			event: novel.Event{Type: "combat", Subject: "Maren", Source: "narration", Values: won, Evidence: "The ore golem fell apart."},
			want:  []string{"combat without an opponent"},
		},
		{
			name:  "a place is no opponent",
			event: novel.Event{Type: "combat", Subject: "Old Tobben", Object: "Ashen War", Source: "narration", Values: won, Evidence: "Old Tobben had fought in the Ashen War."},
			want:  []string{"opponent is a place"},
		},
		{
			name:  "one outcome from the list",
			event: novel.Event{Type: "combat", Subject: "Maren", Object: "ore golem", Source: "narration", Values: value("outcome", "victory", "absolute"), Evidence: "The ore golem fell apart."},
			want:  []string{"combat without one outcome of won, lost, draw or unresolved"},
		},
		{
			name:  "the object of a link has the kind of the link",
			event: novel.Event{Type: "skill", Subject: "Maren", Object: "Ember Hammer", Source: "narration", Evidence: "Maren raised the Ember Hammer."},
			want:  []string{"object of skill event is of kind item"},
		},
		{
			name:  "subject and object differ",
			event: novel.Event{Type: "comparison", Subject: "Maren", Object: "Maren", Source: "narration", Evidence: "The ore golem fell apart."},
			want:  []string{"subject and object are the same"},
		},
		{
			name:  "an owner belongs to a skill",
			event: novel.Event{Type: "stat", Subject: "Ember Strike", Owner: "Maren", Source: "narration", Values: value("mana cost", "20", "absolute"), Evidence: "Ember Strike cost her 20 mana."},
		},
		{
			name:  "an owner on an item",
			event: novel.Event{Type: "stat", Subject: "Ember Hammer", Owner: "Maren", Source: "narration", Values: value("rating", "rare", "absolute"), Evidence: "The Ember Hammer was rated rare."},
			want:  []string{"owner on an event whose subject is no skill"},
		},
	}
	form := func(kind, object, change, label, source, speaker string) novel.Event {
		return novel.Event{Type: kind, Subject: "Maren", Object: object, Change: change, Label: label, Source: source, Speaker: speaker,
			Evidence: "The ore golem fell apart."}
	}
	for _, tt := range []struct {
		name  string
		event novel.Event
		want  []string
	}{
		{"a tie", form("item", "Ember Hammer", "gains", "", "narration", ""), nil},
		{"a tie that nothing is said about", form("item", "Ember Hammer", "none", "", "narration", ""),
			[]string{`change "none" on this event, want one of has, gains, loses`}},
		{"an end that only a quest has", form("item", "Ember Hammer", "completes", "", "narration", ""),
			[]string{`change "completes" on this event, want one of has, gains, loses`}},
		{"a change without a tie", form("item", "", "gains", "", "narration", ""),
			[]string{`change "gains" on this event, want one of none`}},
		{"a disciple", form("affiliation", "Old Tobben", "has", "disciple", "narration", ""), nil},
		{"the leader of a place", form("affiliation", "Ashen War", "has", "lord", "narration", ""), nil},
		{"a bond of an unknown sort", form("affiliation", "Old Tobben", "has", "", "narration", ""), []string{"affiliation without a label"}},
		{"a comparison", form("comparison", "Old Tobben", "none", "stronger", "speech", "Old Tobben"), nil},
		{"a comparison in other words", form("comparison", "Old Tobben", "none", "faster", "speech", "Old Tobben"),
			[]string{"comparison without a label of stronger, weaker, equal"}},
		{"speech from nowhere", form("lore", "", "none", "", "speech", ""), []string{"speech without a speaker"}},
		{"speech of somebody unlisted", form("lore", "", "none", "", "speech", "Quillon"), []string{"speaker not in entity list"}},
		{"a speaker of narration", form("lore", "", "none", "", "narration", "Old Tobben"), []string{"speaker on an event that is no speech"}},
	} {
		tests = append(tests, tt)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, events := check(novel.Output{Entities: checkedEntities, Events: []novel.Event{tt.event}}, checkedChapter)
			if got := events[0].Problems; !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRecheckReplacesTheProblems(t *testing.T) {
	x := novel.Extraction{
		Chapter:  12,
		Entities: []novel.CheckedEntity{{Entity: novel.Entity{Name: "Maren", Named: true, Kind: "character"}, Problems: []string{"an old problem"}}},
		Events:   []novel.CheckedEvent{{Event: novel.Event{Type: "stat", Subject: "Maren", Source: "system", Evidence: "[Strength +2]"}}},
	}
	got := Recheck(x, checkedChapter)
	if got.Chapter != 12 || got.Entities[0].Problems != nil || !reflect.DeepEqual(got.Events[0].Problems, []string{"stat without values"}) {
		t.Errorf("got %+v", got)
	}
}

// A quest and a skill can share a name, somebody can go by a title, and money
// is something to have.
func TestCheckNamesakes(t *testing.T) {
	text := "“The Tidecaller’s Oath” began. Maran, the Tidecaller, had 40 crowns and learned The Tidecaller's Oath."
	entities, events := check(novel.Output{
		Entities: []novel.Entity{
			{Name: "Maran", Named: true, Kind: "character", Aliases: []string{"Tidecaller"}},
			{Name: "Tidecaller", Named: true, Kind: "title"},
			{Name: "The Tidecaller’s Oath", Named: true, Kind: "quest"},
			{Name: "The Tidecaller’s Oath", Named: true, Kind: "skill"},
			{Name: "crowns", Named: true, Kind: "other"},
		},
		Events: []novel.Event{
			{Type: "skill", Subject: "Maran", Object: "The Tidecaller's Oath", Change: "gains", Source: "narration", Time: "now", Evidence: "learned The Tidecaller's Oath"},
			{Type: "item", Subject: "Maran", Object: "crowns", Change: "has", Source: "narration", Time: "now", Evidence: "had 40 crowns",
				Values: []novel.Value{{Attribute: "quantity", Value: "40", Kind: novel.Absolute}}},
		},
	}, text)
	for _, e := range entities {
		if len(e.Problems) > 0 {
			t.Errorf("%s: %q", e.Name, e.Problems)
		}
	}
	for _, e := range events {
		if len(e.Problems) > 0 {
			t.Errorf("%s of %s: %q", e.Type, e.Object, e.Problems)
		}
	}
}
