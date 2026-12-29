package names

import (
	"reflect"
	"testing"
)

func linkedBook() *Book {
	return NewBook([]Mention{
		{ID: 1, Name: "Saltmere", Kind: "place", Named: true, Chapter: 1},
		{ID: 2, Name: "Tide Court", Kind: "faction", Named: true, Chapter: 1},
		{ID: 3, Name: "Vantry", Kind: "place", Named: true, Chapter: 1},
		{ID: 4, Name: "Morrowfen", Kind: "place", Named: true, Chapter: 1},
		{ID: 5, Name: "Vantry", Kind: "character", Named: true, Chapter: 1},
	}, nil, nil)
}

func linkOf(field, inner, outer, label string, from int) Sorting {
	return Sorting{Name: Of(inner, "place"), Field: field, Value: outer, ValueFamily: "place", Label: label, From: from, By: ByPerson}
}

func never(int, Sorting) bool { return false }

func TestLinksOverTime(t *testing.T) {
	book := linkedBook()
	book.Sort([]Sorting{
		linkOf(AsPart, "Saltmere", "Tide Court", "", 2), linkOf(AsPart, "Saltmere", "Vantry", "", 4),
		linkOf(AsPart, "Saltmere", "Tide Court", "former", 5), linkOf(AsPart, "Saltmere", "Vantry", "former", 6),
		linkOf(AsIn, "Saltmere", "Morrowfen", "", 3),
	})
	for upto, want := range map[int][2]string{1: {"", ""}, 2: {"Tide Court", ""}, 3: {"Tide Court", "Morrowfen"},
		4: {"Vantry", "Morrowfen"},
		// That the first link is over says nothing about the second.
		5: {"Vantry", "Morrowfen"},
		// The first does not come back when the second ends.
		6: {"", "Morrowfen"}} {
		entities, _ := book.Entities(upto)
		var got [2]string
		for n, field := range []string{AsPart, AsIn} {
			in := Enclosing(entities, field, never)
			for i, e := range entities {
				if to, ok := in[i]; ok && e.Name == "Saltmere" {
					got[n] = entities[to].Name
					if entities[to].Kind == "character" {
						t.Errorf("chapter %d: a place is inside of a character", upto)
					}
				}
			}
		}
		if got != want {
			t.Errorf("chapter %d: got %q, want %q", upto, got, want)
		}
	}
}

func TestNoCircles(t *testing.T) {
	book := linkedBook()
	book.Sort([]Sorting{linkOf(AsIn, "Saltmere", "Vantry", "", 2), linkOf(AsIn, "Vantry", "Morrowfen", "", 3)})
	id := func(name string) Name { return Of(name, "place") }
	for _, tt := range []struct {
		field, inner, outer string
		from                int
		want                bool
	}{
		{AsIn, "Morrowfen", "Saltmere", 3, true}, {AsIn, "Morrowfen", "Saltmere", 2, false},
		{AsIn, "Saltmere", "Morrowfen", 3, false}, {AsPart, "Morrowfen", "Saltmere", 3, false}, {AsIn, "Vantry", "Vantry", 0, true},
	} {
		if got := book.Circular(tt.field, id(tt.inner), id(tt.outer), tt.from); got != tt.want {
			t.Errorf("Circular(%+v) = %v", tt, got)
		}
	}
	book.Sort([]Sorting{linkOf(AsIn, "Saltmere", "Vantry", "", 2), linkOf(AsIn, "Vantry", "Saltmere", "", 2)})
	entities, _ := book.Entities(2)
	if in := Enclosing(entities, AsIn, never); len(in) != 1 {
		t.Errorf("got %v, want one link of the circle", in)
	}
}

func TestPutALink(t *testing.T) {
	old := linkOf(AsPart, "Saltmere", "Tide Court", "", 2)
	old.By = ByModel
	lies := linkOf(AsIn, "Saltmere", "Morrowfen", "", 2)
	all := Put([]Sorting{lies, old}, linkOf(AsPart, "Saltmere", "Vantry", "", 4))
	want := []Sorting{lies, linkOf(AsPart, "Saltmere", "Tide Court", "", 2), linkOf(AsPart, "Saltmere", "Vantry", "", 4)}
	if !reflect.DeepEqual(all, want) {
		t.Errorf("got %+v, want %+v", all, want)
	}
	if all = Drop(all, want[1]); !reflect.DeepEqual(all, []Sorting{want[0], want[2]}) {
		t.Errorf("got %+v after one was dropped", all)
	}
}
