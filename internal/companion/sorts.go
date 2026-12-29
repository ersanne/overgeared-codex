package companion

import (
	"cmp"
	"net/url"
	"slices"

	"overgeared-codex/internal/codex"
	"overgeared-codex/internal/names"
	"overgeared-codex/internal/textmatch"
)

// called says in words what sort of thing an entity is.
func called(e names.Entity) string {
	word := e.Sort
	switch {
	case e.Sort == "" || e.Sort == "other":
		word = e.Kind
	case e.Kind == "class" && e.Sort == "rank":
		word = "rank of classes"
	case e.Kind == "skill" || e.Kind == "class":
		word += " " + e.Kind
	}
	if e.Earth {
		word += " on Earth"
	}
	return word
}

// worldOf returns the world of an entity as the filter names it.
func worldOf(e names.Entity) string {
	if e.Earth {
		return names.Earth
	}
	return names.Game
}

// belong finds what each place and faction lies in and belongs to, and makes the
// factions that were decided for somebody into events that state them, for both
// sides. These have no number, because no event of a chapter stands behind them.
func (k *known) belong() {
	factions := map[string]int{}
	for i, e := range k.entities {
		if e.Kind != "faction" {
			continue
		}
		for _, id := range e.Names {
			if _, ok := factions[id.Key]; !ok {
				factions[id.Key] = i
			}
		}
	}
	// What was inside of something that came to its end is inside of nothing,
	// until a later chapter says of what.
	ended := func(outer int, s names.Sorting) bool {
		f := k.fate(outer)
		return f.Gone() && s.From <= f.Dead
	}
	k.whole, k.parts = names.Enclosing(k.entities, names.AsPart, ended), map[int][]int{}
	k.lies = names.Enclosing(k.entities, names.AsIn, ended)
	k.laid = names.Enclosing(k.entities, names.AsIn, func(int, names.Sorting) bool { return false })
	for i := range k.entities {
		if to, ok := k.whole[i]; ok {
			k.parts[to] = append(k.parts[to], i)
		}
	}
	k.lose()
	k.decided, k.ranks = map[int][]codex.Event{}, map[[2]int]string{}
	for i, e := range k.entities {
		for _, m := range e.Member {
			to, ok := factions[names.Of(m.Value, "faction").Key]
			if !ok || to == i {
				continue
			}
			event := codex.Event{Chapter: m.From, SubjectID: e.Mentions[0], ObjectID: k.entities[to].Mentions[0]}
			event.Type, event.Subject, event.Object = "affiliation", e.Name, k.entities[to].Name
			event.Change, event.Label, event.Source, event.Time = "has", cmp.Or(m.Label, "member"), "narration", "now"
			delete(k.ranks, [2]int{i, to})
			if m.Former() {
				event.Change = "loses"
			} else if m.Label != "" {
				k.ranks[[2]int{i, to}] = m.Label
			}
			k.decided[i] = append(k.decided[i], event)
			k.decided[to] = append(k.decided[to], event)
		}
	}
}

// lose finds what belonged to each place and faction when it came to its end,
// whatever it belongs to since.
func (k *known) lose() {
	k.lost = map[int][]int{}
	said := map[names.Name][]names.Sorting{}
	for _, s := range k.sortings {
		if s.Field == names.AsPart {
			said[s.Name] = append(said[s.Name], s)
		}
	}
	outer := names.OuterOf(k.entities)
	for i, e := range k.entities {
		if !names.Links(e.Kind) {
			continue
		}
		var all []names.Sorting
		for _, id := range e.Names {
			all = append(all, said[id]...)
		}
		for _, s := range all {
			to, ok := outer.Find(s)
			if !ok || to == i || slices.Contains(k.parts[to], i) || slices.Contains(k.lost[to], i) {
				continue
			}
			f := k.fate(to)
			isIt := func(s names.Sorting) bool { at, ok := outer.Find(s); return ok && at == to }
			if !f.Gone() {
				continue
			}
			if held := names.AtTheEnd(all, f.Dead, isIt); held != nil && isIt(*held) {
				k.lost[to] = append(k.lost[to], i)
			}
		}
	}
}

// wholes returns what a place or a faction belongs to, the nearest first.
func (k *known) wholes(i int) []int { return names.Around(k.whole, i) }

// statedOf returns the events that name the entity, with the factions that
// were decided.
func (k *known) statedOf(i int) []codex.Event {
	if len(k.decided[i]) == 0 {
		return k.eventsOf(i)
	}
	all := append(slices.Clone(k.eventsOf(i)), k.decided[i]...)
	slices.SortStableFunc(all, func(x, y codex.Event) int { return cmp.Compare(x.Chapter, y.Chapter) })
	return all
}

// measuresOf returns the attributes of which the chapters state a value for the
// entity, apart from the rating, which says nothing beyond the head of a page.
func (k *known) measuresOf(i int) map[string]bool {
	if k.measures == nil {
		k.measures = make([]map[string]bool, len(k.entities))
		for _, e := range k.events {
			subject, ok := k.owner[e.SubjectID]
			if !ok || e.Object != "" || e.Doubtful() || e.Time != "now" || e.Temporary != "" || e.Type == "combat" || e.Type == "comparison" {
				continue
			}
			for _, value := range e.Values {
				attribute := textmatch.Normalize(value.Attribute)
				if value.Amount() || slices.Contains([]string{"rating", "grade", "rarity"}, attribute) {
					continue
				}
				if k.measures[subject] == nil {
					k.measures[subject] = map[string]bool{}
				}
				k.measures[subject][attribute] = true
			}
		}
	}
	return k.measures[i]
}

// shared counts the attributes with a value of both entities.
func (k *known) shared(i, j int) int {
	n := 0
	for attribute := range k.measuresOf(i) {
		if k.measuresOf(j)[attribute] {
			n++
		}
	}
	return n
}

// alike reports whether two entities are things of one sort, as far as it is
// known.
func (k *known) alike(i, j int) bool {
	x, y := k.entities[i], k.entities[j]
	return i != j && x.Kind == y.Kind && (being(x.Kind) || x.Sort == y.Sort && x.Earth == y.Earth) && !isNarrator(y)
}

// comparable reports whether there is something to set against the entity.
func (k *known) comparable(i int) bool {
	if being(k.entities[i].Kind) {
		return true
	}
	if len(k.measuresOf(i)) == 0 {
		return false
	}
	for j := range k.entities {
		if k.alike(i, j) && k.shared(i, j) > 0 {
			return true
		}
	}
	return false
}

// sortChoices returns a choice for each sort of a kind that counts holds, or
// none if there are fewer than two.
func sortChoices(kind string, counts map[string]int, picked string, address func(sort string) string) []choice {
	all := 0
	var some []choice
	for _, sort := range names.Sorts[kind] {
		if n := counts[sort]; n > 0 || sort == picked {
			all += n
			some = append(some, choice{Label: sort, Value: sort, Count: n, On: sort == picked, Address: address(sort)})
		}
	}
	if len(some) < 2 && picked == "" {
		return nil
	}
	return append([]choice{{Label: "all", On: picked == "", Address: address("")}}, some...)
}

// pickedSort returns the sort that an address asks for, or an empty string.
func pickedSort(kind, asked string) string {
	if slices.Contains(names.Sorts[kind], asked) {
		return asked
	}
	return ""
}

// set adds a value to a query unless it is empty.
func set(q url.Values, name, value string) {
	if value != "" {
		q.Set(name, value)
	}
}
