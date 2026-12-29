package companion

import (
	"slices"

	"overgeared-codex/internal/names"
)

// pathView is what a place or a faction is inside of, the outermost first.
type pathView struct {
	// Says is how it is inside of them.
	Says  string
	Links []refView
	// Ended is true if that held until the end of the outer one.
	Ended bool
}

// insideRow is a line of a list of what is inside of something.
type insideRow struct {
	refView
	Says string
	// Inside is how many are directly inside of this one in turn.
	Inside int
}

// path returns what surrounds an entity, or else what it belongs to, or nil if
// neither is known.
func (v *view) path(i int) *pathView {
	p := &pathView{Says: "Lies in", Links: v.outer(v.laid, i)}
	if _, ok := v.lies[i]; !ok {
		p.Ended = true
	}
	if len(p.Links) == 0 {
		p = &pathView{Says: "Belongs to", Links: v.outer(v.whole, i)}
	}
	if len(p.Links) == 0 {
		return nil
	}
	slices.Reverse(p.Links)
	return p
}

// within returns what is directly inside of an entity by the links in, in the
// order of the entities.
func (v *view) within(in map[int]int, i int) []int {
	var all []int
	for j := range v.entities {
		if to, ok := in[j]; ok && to == i {
			all = append(all, j)
		}
	}
	return all
}

// insideFolds returns the lists of what lies in a place or a faction and of what
// belongs to it.
func (v *view) insideFolds(i int) []foldView {
	fold := func(name, id string, in map[int]int, all []int) foldView {
		f := foldView{Name: name, ID: id, Count: len(all)}
		for _, j := range all {
			says := v.saysOfPlace(j, v.fate(j), i)
			f.Inside = append(f.Inside, insideRow{v.nameOf(j), says, len(v.within(in, j))})
		}
		f.Lead = leading(f.Inside)
		return f
	}
	lost := fold("Parts "+untilTheEnd, "", v.whole, v.lost[i])
	return []foldView{fold("In it", "inside", v.laid, v.within(v.laid, i)), fold("Parts", "parts", v.whole, v.parts[i]), lost}
}

// deepest is how many levels a list sets apart.
const deepest = 6

// branch is an entity in a list that stands as a tree, and how deep it stands.
type branch struct{ entity, depth int }

// asTree puts each of the listed entities below the nearest one in the list that
// it is inside of, and keeps their order otherwise.
func asTree(in map[int]int, listed []int) []branch {
	has := map[int]bool{}
	for _, i := range listed {
		has[i] = true
	}
	var tops []int
	below := map[int][]int{}
	for _, i := range listed {
		around := names.Around(in, i)
		if n := slices.IndexFunc(around, func(to int) bool { return has[to] }); n >= 0 {
			below[around[n]] = append(below[around[n]], i)
		} else {
			tops = append(tops, i)
		}
	}
	var all []branch
	var add func(i, depth int)
	add = func(i, depth int) {
		all = append(all, branch{i, min(depth, deepest)})
		for _, j := range below[i] {
			add(j, depth+1)
		}
	}
	for _, i := range tops {
		add(i, 0)
	}
	return all
}

// linksOf returns the links that arrange the entities of a kind, or nil.
func (v *view) linksOf(kind string) map[int]int {
	switch kind {
	case "place":
		return v.laid
	case "faction":
		return v.whole
	}
	return nil
}
