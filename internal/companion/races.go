package companion

import (
	"cmp"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"unicode"

	"overgeared-codex/internal/names"
)

// racesView is the page of the races, each with those that the chapters say are
// of it.
type racesView struct {
	Parts []choice
	Races []raceRow
	// Picked is the race shown beside the list. Opened is true if the address
	// names it, and Back leads to the list without it.
	Picked *raceView
	Opened bool
	Back   string
}

// raceRow is a line of the list.
type raceRow struct {
	// Race is the race with the one before it that it is a branch of, and Name
	// how the page writes it.
	Race, Name string
	Branch     bool
	// Beings counts those of the race and its branches.
	Beings  int
	Address string
	On      bool
}

// raceView is a race with its branches.
type raceView struct {
	raceRow
	// Of is the race that it is a branch of, or nil.
	Of *raceRow
	// First is the chapter that first says that somebody is of the race.
	First   int
	Highest *memberView
	Groups  []raceGroup
	// Peoples are the factions and groups that are of the race as a whole.
	Peoples []refView
}

// unbranched heads those of whom no chapter says of which branch they are.
const unbranched = "No branch stated"

// raceGroup is those of a race itself, of one of its branches, or those who
// were of it before.
type raceGroup struct {
	Name    string
	Address string
	Members []memberView
}

// boardOfPeople returns the two views of the page of the characters.
func (v *view) boardOfPeople(races bool) []choice {
	if !slices.ContainsFunc(v.entities, func(e names.Entity) bool { return len(e.Races) > 0 }) {
		return nil
	}
	return []choice{{Label: "List", Address: pageAt(v.Upto, "/characters"), On: !races}, {Label: "Races", Value: "races", Address: pageAt(v.Upto, "/races"), On: races}}
}

// RaceAt is the address of the page of a race.
func (v *view) RaceAt(race string) string {
	return withQuery(pageAt(v.Upto, "/races"), url.Values{"of": {race}})
}

// capital writes a word with a capital.
func capital(s string) string {
	r := []rune(s)
	if len(r) > 0 {
		r[0] = unicode.ToUpper(r[0])
	}
	return string(r)
}

func (v *view) raceRow(race string) raceRow {
	return raceRow{Race: race, Name: capital(names.Race{Name: race}.Own()), Branch: strings.Contains(race, "/"), Address: v.RaceAt(race)}
}

func (s *Server) races(v *view, r *http.Request) error {
	v.Section = "characters"
	page := &racesView{Parts: v.boardOfPeople(true), Back: pageAt(v.Upto, "/races")}
	beings := map[string]int{}
	for _, e := range v.entities {
		of := map[string]bool{}
		for _, race := range e.Races {
			// A race that only has members in its branches has a line too.
			parent, _, _ := strings.Cut(race.Name, "/")
			for _, name := range []string{race.Name, parent} {
				if _, ok := beings[name]; !ok {
					beings[name] = 0
				}
				if being(e.Kind) && !race.Former() && !of[name] {
					of[name] = true
					beings[name]++
				}
			}
		}
	}
	for race, n := range beings {
		row := v.raceRow(race)
		row.Beings = n
		page.Races = append(page.Races, row)
	}
	// A branch stands below its race.
	slices.SortFunc(page.Races, func(x, y raceRow) int {
		ofX, _, _ := strings.Cut(x.Race, "/")
		ofY, _, _ := strings.Cut(y.Race, "/")
		if ofX != ofY {
			return cmp.Or(cmp.Compare(beings[ofY], beings[ofX]), cmp.Compare(ofX, ofY))
		}
		if x.Branch != y.Branch {
			return map[bool]int{true: 1, false: -1}[x.Branch]
		}
		return cmp.Or(cmp.Compare(y.Beings, x.Beings), cmp.Compare(x.Race, y.Race))
	})
	if len(page.Races) > 0 {
		at := slices.IndexFunc(page.Races, func(row raceRow) bool { return row.Race == r.FormValue("of") })
		page.Opened, at = at >= 0, max(0, at)
		page.Races[at].On = true
		page.Picked = v.race(page.Races[at])
	}
	v.Races = page
	return nil
}

// race returns who is of a race, the most present first.
func (v *view) race(row raceRow) *raceView {
	view := &raceView{raceRow: row}
	if parent, _, ok := strings.Cut(row.Race, "/"); ok {
		of := v.raceRow(parent)
		view.Of = &of
	}
	groups := map[string]*raceGroup{}
	const over = "\n"
	for i, e := range v.entities {
		listed := map[string]bool{}
		for _, race := range e.Races {
			if !names.Within(race.Name, row.Race) {
				continue
			}
			if !being(e.Kind) {
				if ref := v.nameOf(i); !slices.Contains(view.Peoples, ref) {
					view.Peoples = append(view.Peoples, ref)
				}
				continue
			}
			if view.First == 0 || race.From < view.First {
				view.First = race.From
			}
			key := race.Name
			if race.Former() {
				key = over
			}
			if listed[key] {
				continue
			}
			listed[key] = true
			m := memberView{refView: v.nameOf(i), Fate: v.fate(i)}
			if !race.Former() {
				m.Label = race.Label
			}
			if points := v.state(i).Levels(); len(points) > 0 {
				m.Level, m.HasLevel = points[len(points)-1].Level, true
			}
			if m.HasLevel && !race.Former() && (view.Highest == nil || m.Level > view.Highest.Level) {
				view.Highest = &m
			}
			if groups[key] == nil {
				g := &raceGroup{Name: unbranched}
				switch key {
				case row.Race:
				case over:
					g.Name = "Were once"
				default:
					g.Name, g.Address = capital(race.Own()), v.RaceAt(race.Name)
				}
				groups[key] = g
			}
			groups[key].Members = append(groups[key].Members, m)
		}
	}
	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	rank := func(key string) int {
		switch key {
		case row.Race:
			return 0
		case over:
			return 2
		}
		return 1
	}
	slices.SortFunc(keys, func(x, y string) int {
		return cmp.Or(cmp.Compare(rank(x), rank(y)), cmp.Compare(len(groups[y].Members), len(groups[x].Members)), cmp.Compare(x, y))
	})
	for _, key := range keys {
		view.Groups = append(view.Groups, *groups[key])
	}
	if len(view.Groups) == 1 && view.Groups[0].Name == unbranched {
		view.Groups[0].Name = "Who is one"
	}
	return view
}

// nameOf returns the name of an entity with its page.
func (v *view) nameOf(i int) refView {
	return refView{Text: v.entities[i].Name, ID: v.entities[i].Mentions[0]}
}
