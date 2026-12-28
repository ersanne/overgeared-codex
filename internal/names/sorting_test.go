package names

import (
	"reflect"
	"testing"
)

func TestSortReplacesPerField(t *testing.T) {
	maren, hammer := Of("Maren", "character"), Of("Ember Hammer", "item")
	race := func(value, by string, from int) Sorting {
		return Sorting{Name: maren, Field: AsRace, Value: value, From: from, By: by}
	}
	tool := Sorting{Name: hammer, Field: AsSort, Value: "tool", By: ByModel}
	all := Sort(nil, tool, race("elf", ByModel, 1), race("giant", ByModel, 4))
	if len(all) != 3 {
		t.Fatalf("got %+v, want all three", all)
	}
	// A person replaces all that a model said about the field, and nothing
	// else.
	all = Sort(all, race("selkie", ByPerson, 2))
	if want := []Sorting{tool, race("selkie", ByPerson, 2)}; !reflect.DeepEqual(all, want) {
		t.Errorf("got %+v, want %+v", all, want)
	}
	if after := Sort(all, race("elf", ByModel, 1)); !reflect.DeepEqual(after, all) {
		t.Errorf("a model overruled a person: %+v", after)
	}
	if left := Unsort(all, AsRace, maren); !reflect.DeepEqual(left, []Sorting{tool}) {
		t.Errorf("got %+v, want only the sort", left)
	}
}

func TestSortingsOfAnEntity(t *testing.T) {
	book := NewBook([]Mention{
		{ID: 1, Name: "Maren", Kind: "character", Named: true, Chapter: 1},
		{ID: 2, Name: "Night Warden", Kind: "title", Named: true, Chapter: 1},
		{ID: 3, Name: "Ember Hammer", Kind: "item", Named: true, Chapter: 1},
	}, nil, nil)
	maren := Of("Maren", "character")
	race := func(value, label string, from int) Sorting {
		return Sorting{Name: maren, Field: AsRace, Value: value, Label: label, From: from}
	}
	book.Sort([]Sorting{
		race("elf", "", 1), race("elf/wood elf", "", 3), race("elf/wood elf", "former", 5), race("giant", "half", 5),
		{Name: maren, Field: AsMember, Value: "Night Wardens", Label: "3rd", From: 4},
		{Name: Of("Ember Hammer", "item"), Field: AsSort, Value: "city"},
	})
	tests := []struct {
		upto, member int
		want         []Race
	}{
		{1, 0, []Race{{"elf", "", 1}}},
		// The branch says more than the race.
		{3, 0, []Race{{"elf/wood elf", "", 3}}},
		// Who is of a branch no more need not be of its race.
		{5, 1, []Race{{"giant", "half", 5}, {"elf/wood elf", "former", 5}}},
	}
	for _, tt := range tests {
		entities, _ := book.Entities(tt.upto)
		for _, e := range entities {
			if e.Name != "Maren" {
				continue
			}
			if !reflect.DeepEqual(e.Races, tt.want) || len(e.Member) != tt.member {
				t.Errorf("chapter %d: got %+v and %+v, want %+v and %d factions", tt.upto, e.Races, e.Member, tt.want, tt.member)
			}
		}
	}
	entities, _ := book.Entities(5)
	for _, e := range entities {
		if e.Name == "Ember Hammer" && e.Sort != "" {
			t.Errorf("an item is a %s", e.Sort)
		}
	}
}

func TestPartOfAFaction(t *testing.T) {
	book := NewBook([]Mention{
		{ID: 1, Name: "Oru's Lanterns", Kind: "faction", Named: true, Chapter: 1},
		{ID: 2, Name: "Maren", Kind: "character", Named: true, Chapter: 1},
	}, nil, nil)
	part := func(name, kind, whole, label string, from int) Sorting {
		return Sorting{Name: Of(name, kind), Field: AsPart, Value: whole, Label: label, From: from}
	}
	book.Sort([]Sorting{
		part("Oru's Lanterns", "faction", "Oru Church", "", 2), part("Oru's Lanterns", "faction", "Tide Court", "", 4),
		part("Oru's Lanterns", "faction", "Tide Court", "former", 6), part("Maren", "character", "Oru Church", "", 1),
	})
	for upto, want := range map[int]string{1: "", 2: "Oru Church", 5: "Tide Court", 6: ""} {
		entities, _ := book.Entities(upto)
		for _, e := range entities {
			got := ""
			if e.Part != nil {
				got = e.Part.Value
			}
			if e.Kind == "faction" && got != want || e.Kind != "faction" && got != "" {
				t.Errorf("chapter %d: %s is a part of %q, want %q", upto, e.Name, got, want)
			}
		}
	}
}

func TestSameWords(t *testing.T) {
	for _, tt := range []struct {
		x, y, kind string
		want       bool
	}{
		{"Followers of Oru", "Oru Church", "faction", true},
		{"Community of Grey Hares", "Grey Hare Community", "faction", true},
		{"Oru's Lanterns", "Oru Church", "faction", false},
		{"Blessing of Oru", "Oru's Blessing", "skill", true},
		{"Oru Priest", "Oru Follower", "class", false},
	} {
		if got := sameWords(Of(tt.x, tt.kind), Of(tt.y, tt.kind)); got != tt.want {
			t.Errorf("sameWords(%s, %s) = %v", tt.x, tt.y, got)
		}
	}
}

func TestWithin(t *testing.T) {
	for _, tt := range []struct {
		race, other string
		want        bool
	}{{"elf", "elf", true}, {"elf/wood elf", "elf", true}, {"elf", "elf/wood elf", false}, {"elfin", "elf", false}} {
		if got := Within(tt.race, tt.other); got != tt.want {
			t.Errorf("Within(%s, %s) = %v", tt.race, tt.other, got)
		}
	}
}
