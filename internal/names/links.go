package names

import (
	"cmp"
	"slices"
)

// linkKinds are the kinds of entities that can be inside of another one.
var linkKinds = []string{"place", "faction"}

// Links reports whether an entity of the kind can be inside of another one.
func Links(kind string) bool { return slices.Contains(linkKinds, kind) }

// IsLink reports whether a field of a Sorting says what an entity is inside of.
func IsLink(field string) bool { return field == AsIn || field == AsPart }

// Link returns what is said about the entity in a field that IsLink, or nil.
func (e Entity) Link(field string) *Sorting {
	if field == AsIn {
		return e.Lies
	}
	return e.Part
}

// AtTheEnd returns the statement about a link that held when an entity came to
// its end in a chapter, or nil. What the same chapter says about others, or that
// the link is over, comes after the end. isIt reports whether a statement names
// the entity.
func AtTheEnd(all []Sorting, chapter int, isIt func(Sorting) bool) *Sorting {
	var until []Sorting
	for _, s := range all {
		if s.From < chapter || s.From == chapter && !s.Former() && isIt(s) {
			until = append(until, s)
		}
	}
	return holding(until)
}

// holding returns the one of the statements about a link that holds: the
// latest, unless one says that this very link is over. An earlier one does not
// come back when a later one ends.
func holding(all []Sorting) *Sorting {
	var held *Sorting
	for i, s := range all {
		if !s.Former() && (held == nil || s.From >= held.From) {
			held = &all[i]
		}
	}
	if held != nil && slices.ContainsFunc(all, func(s Sorting) bool {
		return s.Former() && s.From >= held.From && s.valueKey() == held.valueKey()
	}) {
		return nil
	}
	return held
}

// valueKey is the key of the name in the value of a link.
func (s Sorting) valueKey() string { return Of(s.Value, "place").Key }

// Outer finds the entities that links name.
type Outer struct {
	byName  map[Name]int
	faction map[string]int
}

// OuterOf returns what the links to the entities can name.
func OuterOf(entities []Entity) Outer {
	o := Outer{map[Name]int{}, map[string]int{}}
	for i, e := range entities {
		if !Links(e.Kind) {
			continue
		}
		for _, id := range e.Names {
			o.byName[id] = i
			if _, ok := o.faction[id.Key]; !ok && e.Kind == "faction" {
				o.faction[id.Key] = i
			}
		}
	}
	return o
}

// Find returns the entity that a link names. Without the family of the name it
// is a faction.
func (o Outer) Find(s Sorting) (int, bool) {
	if s.ValueFamily == "" {
		i, ok := o.faction[s.valueKey()]
		return i, ok
	}
	i, ok := o.byName[Name{s.valueKey(), s.ValueFamily}]
	return i, ok
}

// Enclosing returns what each entity is directly inside of by the links of a
// field. A link that would close a circle is left out, and so is one that is
// over because of what became of the outer entity.
func Enclosing(entities []Entity, field string, over func(outer int, s Sorting) bool) map[int]int {
	o := OuterOf(entities)
	in := map[int]int{}
	for i, e := range entities {
		s := e.Link(field)
		if s == nil {
			continue
		}
		if to, ok := o.Find(*s); ok && !slices.Contains(Around(in, to), i) && to != i && !over(to, *s) {
			in[i] = to
		}
	}
	return in
}

// Around returns what an entity is inside of, the nearest first.
func Around(in map[int]int, i int) []int {
	var all []int
	for to, ok := in[i]; ok; to, ok = in[to] {
		all = append(all, to)
	}
	return all
}

// Circular reports whether a link from inner to outer would close a circle, as
// of chapter upto or the first one that has both.
func (b *Book) Circular(field string, inner, outer Name, upto int) bool {
	entities, _ := b.Entities(max(upto, b.First(inner), b.First(outer)))
	at := func(id Name) int {
		return slices.IndexFunc(entities, func(e Entity) bool { return slices.Contains(e.Names, id) })
	}
	from, to := at(inner), at(outer)
	in := Enclosing(entities, field, func(int, Sorting) bool { return false })
	return from == to || slices.Contains(Around(in, to), from)
}

// Linked returns the statement that a link of a field from one entity to another
// holds from a chapter on, or that it is over. It is about the name that has
// such statements already, and one that ends a link names the outer entity as
// the statement that it ends does.
func (b *Book) Linked(field string, inner, outer Entity, from int, over bool) Sorting {
	id := b.nameOf(inner)
	var before []Sorting
	for _, name := range inner.Names {
		for _, s := range b.sortings[name] {
			if s.Field == field {
				before = append(before, s)
			}
		}
	}
	if len(before) > 0 {
		id = before[0].Name
	}
	s := Sorting{Name: id, Field: field, Value: outer.Name, From: from, By: ByPerson}
	if to := b.nameOf(outer); s.valueKey() == to.Key {
		s.ValueFamily = to.Family
	} else {
		s.Value, s.ValueFamily = to.Key, to.Family
	}
	if over {
		s.Label = former
		o := OuterOf([]Entity{outer})
		slices.SortStableFunc(before, func(x, y Sorting) int { return cmp.Compare(y.From, x.From) })
		for _, old := range before {
			if _, ok := o.Find(old); ok && !old.Former() && old.From <= from {
				s.Value, s.ValueFamily = old.Value, old.ValueFamily
				break
			}
		}
	}
	return s
}

// nameOf returns the one of the names of an entity that its heading spells, or
// else the first.
func (b *Book) nameOf(e Entity) Name {
	for _, id := range e.Names {
		if Of(b.Spelling(id), b.Kind(id)) == Of(e.Name, b.Kind(id)) {
			return id
		}
	}
	return e.Names[0]
}

// Put returns all with a statement about a link, in place of another one from
// the same chapter. The others about the link of the name stay, and count as
// what a person said, who saw them.
func Put(all []Sorting, s Sorting) []Sorting {
	all = append(Drop(all, s), s)
	slices.SortStableFunc(all, Sorting.Compare)
	return all
}

// Drop returns all without what is said about a link of a name from the chapter
// of the given statement.
func Drop(all []Sorting, s Sorting) []Sorting {
	var kept []Sorting
	for _, o := range all {
		if o.Name == s.Name && o.Field == s.Field {
			if o.From == s.From {
				continue
			}
			o.By = ByPerson
		}
		kept = append(kept, o)
	}
	return kept
}
