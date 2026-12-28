package companion

import (
	"cmp"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"overgeared-codex/internal/fold"
)

const (
	// shownPeople is how many characters the page shows at first.
	shownPeople = 60
	// shownSides is how many factions the page offers to pick from.
	shownSides = 14
	// lately is how many chapters back somebody still counts as around.
	lately = 50
)

// charactersView is the page that sets all characters side by side.
type charactersView struct {
	People []personView
	// Total counts the characters that the address asks for, and All is true
	// if all of them are shown.
	Total int
	All   bool
	Sort  string
	Sorts []choice
	Parts []choice
	// Faction is the number of the faction whose people are shown, or 0.
	Faction     int64
	FactionName string
	Factions    []choice
	// More is the address that shows all.
	More string
	// Picked is who is shown beside the list: whoever the address names, for
	// which Opened is true, or the first. It is nil for an empty list.
	Picked *entityView
	Opened bool
	// Back leads to the list without a pick.
	Back string
}

// choice is a filter that a page offers.
type choice struct {
	Label string
	Value string
	Count int
	On    bool
	// Address leads to the page with this choice.
	Address string
}

type personView struct {
	rowView
	Faction refView
	Fate    fateView
	// Address leads to the list with this one beside it, and On is true if it
	// is.
	Address string
	On      bool
	exact   int
}

// sorts are the orders of the page. The first is the usual one.
var sorts = []struct{ value, label string }{
	{"presence", "most present"}, {"level", "highest level"}, {"lately", "around lately"}, {"new", "newest"},
}

func (s *Server) characters(v *view, r *http.Request) error {
	c := &charactersView{Sort: sorts[0].value, All: r.FormValue("all") != ""}
	if slices.ContainsFunc(sorts, func(s struct{ value, label string }) bool { return s.value == r.FormValue("sort") }) {
		c.Sort = r.FormValue("sort")
	}
	c.Faction = v.picked(r.FormValue("faction"))

	address := func(sort string, faction int64, all bool, of int64) string {
		q := url.Values{}
		if sort != sorts[0].value {
			q.Set("sort", sort)
		}
		if faction != 0 {
			q.Set("faction", formatID(faction))
		}
		if all {
			q.Set("all", "1")
		}
		if of != 0 {
			q.Set("of", formatID(of))
		}
		return withQuery(pageAt(v.Upto, "/characters"), q)
	}

	now := v.roster()
	sizes := map[int]int{} // how many characters each faction has
	for i, e := range v.entities {
		if e.Kind != "character" || isNarrator(e) {
			continue
		}
		p := personView{rowView: v.row(i)}
		p.Now = now[i]
		sides := v.sides(i)
		for _, l := range sides {
			sizes[l.To.Entity]++
		}
		if c.Faction != 0 && !slices.ContainsFunc(sides, func(l fold.Link) bool { return v.entities[l.To.Entity].Mentions[0] == c.Faction }) {
			continue
		}
		if len(sides) > 0 {
			p.Faction = v.Link(sides[0].To)
		}
		p.Fate = v.fate(i)
		if points := v.state(i).Levels(); len(points) > 0 {
			p.exact = points[len(points)-1].Level
		}
		c.People = append(c.People, p)
	}

	switch c.Sort {
	case "level":
		slices.SortStableFunc(c.People, func(x, y personView) int { return cmp.Compare(y.exact, x.exact) })
	case "new":
		slices.SortStableFunc(c.People, func(x, y personView) int { return cmp.Compare(y.Entity.First, x.Entity.First) })
	case "lately":
		counts := map[int64]int{}
		for _, p := range c.People {
			counts[p.ID] = v.recent(v.owner[p.ID])
		}
		slices.SortStableFunc(c.People, func(x, y personView) int { return cmp.Compare(counts[y.ID], counts[x.ID]) })
	}
	c.Total = len(c.People)
	of := v.picked(r.FormValue("of"))
	at := slices.IndexFunc(c.People, func(p personView) bool { return p.ID == of })
	c.Opened, at = at >= 0, max(0, at)
	if !c.All && c.Total > shownPeople {
		// Whoever is picked stays in the list.
		c.People = append(slices.Clip(c.People[:shownPeople]), c.People[max(at, shownPeople):max(at+1, shownPeople)]...)
		at = min(at, len(c.People)-1)
		c.More = address(c.Sort, c.Faction, true, 0)
	}
	for i := range c.People {
		c.People[i].On, c.People[i].Address = i == at, address(c.Sort, c.Faction, c.All, c.People[i].ID)
	}
	if len(c.People) > 0 {
		c.Picked = v.brief(v.owner[c.People[at].ID])
	}
	c.Back = address(c.Sort, c.Faction, c.All, 0)

	for _, s := range sorts {
		c.Sorts = append(c.Sorts, choice{Label: s.label, Value: s.value, On: s.value == c.Sort, Address: address(s.value, c.Faction, false, 0)})
	}
	for i, n := range sizes {
		if n > 1 {
			e := v.entities[i]
			c.Factions = append(c.Factions, choice{Label: e.Name, Value: formatID(e.Mentions[0]), Count: n, On: e.Mentions[0] == c.Faction, Address: address(c.Sort, e.Mentions[0], false, 0)})
		}
		if v.entities[i].Mentions[0] == c.Faction {
			c.FactionName = v.entities[i].Name
		}
	}
	slices.SortFunc(c.Factions, func(x, y choice) int {
		return cmp.Or(cmp.Compare(y.Count, x.Count), cmp.Compare(x.Label, y.Label))
	})
	// The faction that is picked is always among those offered.
	if at := slices.IndexFunc(c.Factions, func(f choice) bool { return f.On }); at >= shownSides {
		c.Factions[shownSides-1] = c.Factions[at]
	}
	c.Factions = c.Factions[:min(len(c.Factions), shownSides)]
	c.Factions = append([]choice{{Label: "everybody", On: c.Faction == 0, Address: address(c.Sort, 0, false, 0)}}, c.Factions...)

	c.Parts = v.boardOfPeople(false)
	v.Characters = c
	return nil
}

// scale numbers the first chapter, the last and a few round ones between them.
// They stand at shares of the width in percent.
func scale(upto int) []axisLabel {
	return (&chartView{W: 100, Right: 100, from: 1, to: upto}).ends()
}

// picked returns the ID by which the view knows the entity that an address
// names. An address from another chapter can hold the ID of a name that is one
// with an earlier name by now.
func (v *view) picked(value string) int64 {
	id, _ := strconv.ParseInt(value, 10, 64)
	if i, ok := v.owner[id]; ok {
		return v.entities[i].Mentions[0]
	}
	return id
}

func withQuery(path string, q url.Values) string {
	if len(q) == 0 {
		return path
	}
	return path + "?" + q.Encode()
}

// sides returns the ties of an entity to factions that hold, the one that the
// chapters state most first.
func (v *view) sides(i int) []fold.Link {
	var all []fold.Link
	for _, g := range v.state(i).Has {
		if g.Type != "affiliation" {
			continue
		}
		for _, l := range g.Links {
			if l.To.Entity >= 0 && v.entities[l.To.Entity].Kind == "faction" && bondOf(l.Label) != enmity {
				all = append(all, l)
			}
		}
	}
	slices.SortStableFunc(all, func(x, y fold.Link) int { return cmp.Compare(y.Count, x.Count) })
	return all
}
