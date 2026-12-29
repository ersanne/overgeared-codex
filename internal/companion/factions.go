package companion

import (
	"cmp"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"overgeared-codex/internal/fold"
	"overgeared-codex/internal/names"
)

// shownMembers is how many people a roll names in one rank.
const shownMembers = 18

// factionsView is the page of the factions with their people.
type factionsView struct {
	// Show is empty for the list and "realm" for the map, and Parts are the
	// two, or empty if there is too little for a map.
	Show  string
	Parts []choice
	// Realm is the map, or nil while the list shows.
	Realm *realmView
	// Factions are all of them, those of the most chapters first and the parts
	// of one below it.
	Factions []factionRow
	// Sort is the sort that the list keeps to, or empty, and Sorts what it
	// offers.
	Sort  string
	Sorts []choice
	// World is the world that the list keeps to, or empty, and Worlds what it
	// offers, or empty if all factions are in one.
	World  string
	Worlds []choice
	// Picked is the one shown beside the list with its people. Opened is true
	// if the address names it, and Back leads to the list without it.
	Picked *factionView
	Opened bool
	Back   string
}

// factionRow is a line of the list.
type factionRow struct {
	rowView
	// People is how many hold a place in it.
	People int
	// Part is true for one that stands below the faction it is a part of.
	Part    bool
	Fate    fateView
	Address string
	On      bool
}

type factionView struct {
	rowView
	Fate     fateView
	Presence presenceView
	About    string
	// Members is how many people hold a place in it, and Highest the member
	// with the highest exact level, if any has one.
	Members int
	Highest *memberView
	Ranks   []rankView
	// Whole is the faction that it is a part of, or nil, and Parts are its own.
	Whole *refView
	Parts []refView
	// Lost are the parts that it had until its end.
	Lost []refView
	// Allies and Enemies are the factions it stands with and against.
	Allies, Enemies []refView
	// Stated is the number of members that the chapters state, or empty.
	Stated string
}

// rankView is the people of a faction that have the same place in it.
type rankView struct {
	Name string
	// Leads is true for those at the head.
	Leads   bool
	Members []memberView
	More    int
}

type memberView struct {
	refView
	Label    string
	Level    int
	HasLevel bool
	Fate     fateView
	Claim    bool
	count    int
}

// headWords are the words in a label of those who lead, and officeWords of
// those who hold an office. Everybody else is a member.
var (
	headWords = []string{"leader", "king", "queen", "emperor", "empress", "founder", "owner", "lord", "lady", "ruler", "chairman", "pope", "master",
		"head", "president", "guildmaster", "chief", "patriarch", "duke", "director", "boss"}
	officeWords = []string{"representative", "second-in-command", "captain", "commander", "administrator", "staff", "vice", "deputy", "executive", "elder",
		"prince", "princess", "minister", "manager", "pillar", "protector", "general", "saintess", "marshal", "marquis", "earl", "viscount", "baron", "noble", "retainer", "officer"}
)

// placeOf returns which rank a label belongs to: 0 leads, 1 holds an office, 2
// is a member.
func placeOf(label string) int {
	words := strings.Fields(strings.ToLower(label))
	has := func(from []string) bool {
		return slices.ContainsFunc(words, func(w string) bool { return slices.Contains(from, w) })
	}
	switch {
	case has(officeWords): // "vice leader" and "chief of staff" hold an office
		return 1
	case has(headWords):
		return 0
	}
	return 2
}

var ordinals = regexp.MustCompile(`^(\d+)(?:st|nd|rd|th)$`)

// ordinal returns the number that a label is, or 0.
func ordinal(label string) int {
	if m := ordinals.FindStringSubmatch(label); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n
	}
	return 0
}

var rankNames = []string{"Leads", "Holds an office", "Belongs to it"}

func (s *Server) factions(v *view, r *http.Request) error {
	page := pageAt(v.Upto, "/factions")
	f := &factionsView{Sort: pickedSort("faction", r.FormValue("sort"))}
	if world := r.FormValue("world"); slices.Contains(names.Worlds, world) {
		f.World = world
	}
	address := func(world, sort string, of int64) string {
		q := url.Values{}
		set(q, "world", world)
		set(q, "sort", sort)
		if of != 0 {
			q.Set("of", formatID(of))
		}
		return withQuery(page, q)
	}
	f.Back = address(f.World, f.Sort, 0)
	counts, worlds := map[string]int{}, map[string]int{}
	of := v.picked(r.FormValue("of"))
	var listed []int
	for i, e := range v.entities {
		if e.Kind != "faction" {
			continue
		}
		if f.Sort == "" || f.Sort == e.Sort {
			worlds[worldOf(e)]++
		}
		if f.World != "" && f.World != worldOf(e) {
			continue
		}
		counts[e.Sort]++
		if f.Sort != "" && f.Sort != e.Sort {
			continue
		}
		listed = append(listed, i)
	}
	at := 0
	var add func(i int, part bool)
	add = func(i int, part bool) {
		row := factionRow{rowView: v.row(i), People: v.people(i), Part: part, Fate: v.fate(i)}
		row.Address = address(f.World, f.Sort, row.ID)
		if row.ID == of {
			at, f.Opened = len(f.Factions), true
		}
		f.Factions = append(f.Factions, row)
		for _, p := range v.parts[i] {
			if slices.Contains(listed, p) {
				add(p, true)
			}
		}
	}
	for _, i := range listed {
		// A part whose whole is of another sort than the list stands by itself.
		if whole, ok := v.whole[i]; !ok || !slices.Contains(listed, whole) {
			add(i, false)
		}
	}
	f.Sorts = sortChoices("faction", counts, f.Sort, func(sort string) string { return address(f.World, sort, 0) })
	if f.World != "" || worlds[names.Earth] > 0 && worlds[names.Game] > 0 {
		f.Worlds = []choice{{Label: "both", On: f.World == "", Address: address("", f.Sort, 0)}}
		for _, world := range names.Worlds {
			label := map[string]string{names.Game: "in the game", names.Earth: "on Earth"}[world]
			f.Worlds = append(f.Worlds, choice{Label: label, Value: world, Count: worlds[world], On: f.World == world, Address: address(world, f.Sort, 0)})
		}
	}
	if realm := v.realm(false); realm != nil {
		if r.FormValue("show") == "realm" {
			f.Show, f.Realm = "realm", realm
		}
		f.Parts = []choice{{Label: "List", Address: page, On: f.Show == ""}, {Label: "Realm", Value: "realm", Address: page + "?show=realm", On: f.Show == "realm"}}
	}
	if len(f.Factions) > 0 && f.Show == "" {
		f.Factions[at].On = true
		i := v.owner[f.Factions[at].ID]
		picked := v.faction(i)
		picked.About = v.telling(i).Text
		f.Picked = &picked
	}
	v.Factions = f
	return nil
}

// people counts those who hold a place in a faction.
func (v *view) people(i int) int {
	n := 0
	for _, g := range v.state(i).HeldBy {
		if g.Type != "affiliation" {
			continue
		}
		for _, l := range g.Links {
			if l.To.Entity >= 0 && v.member(l) {
				n++
			}
		}
	}
	return n
}

// member reports whether a tie to a faction is that of somebody who belongs to
// it.
func (v *view) member(l fold.Link) bool {
	to := v.entities[l.To.Entity]
	return bondOf(l.Label) != enmity && !allied(l.Label) && being(to.Kind) && !isNarrator(to)
}

// allied reports whether a label says that two stand together without one being
// a part of the other.
func allied(label string) bool {
	words := strings.Fields(strings.ToLower(label))
	return slices.ContainsFunc([]string{"ally", "allies", "tributary"}, func(w string) bool { return slices.Contains(words, w) })
}

// lastWords is how many statements of a tie decide what it is called.
const lastWords = 8

// places returns what an entity is to those it is tied to, or what they are to
// it if it is the object of the ties. The latest statement alone can call a
// king a member, so the word that the latest few use most counts, and member
// counts half, because it is true for everybody.
func (v *view) places(i int, subject bool) map[int]string {
	words := map[int]map[string]int{}
	total := map[int]int{}
	ended := map[int]bool{} // what was said before a tie ended says nothing about now
	for _, e := range slices.Backward(v.statedOf(i)) {
		if e.Type != "affiliation" || e.Label == "" && e.Change != "loses" || e.Doubtful() || e.Time != "now" || e.Temporary != "" || e.Change == "none" || bondOf(e.Label) == enmity {
			continue
		}
		own, other := e.SubjectID, e.ObjectID
		if !subject {
			own, other = other, own
		}
		if at, ok := v.owner[own]; !ok || at != i {
			continue
		}
		to, ok := v.owner[other]
		if !ok || ended[to] || total[to] == lastWords {
			continue
		}
		if e.Change == "loses" {
			ended[to] = true
			continue
		}
		if words[to] == nil {
			words[to] = map[string]int{}
		}
		total[to]++
		weight := 2
		if placeOf(e.Label) == 2 {
			weight = 1
		}
		words[to][e.Label] += weight
	}
	places := map[int]string{}
	for to, counts := range words {
		for word, n := range counts {
			if have := counts[places[to]]; n > have || n == have && word < places[to] {
				places[to] = word
			}
		}
	}
	for to := range words {
		pair := [2]int{to, i}
		if subject {
			pair = [2]int{i, to}
		}
		if rank := v.ranks[pair]; rank != "" {
			places[to] = rank
		}
	}
	return places
}

// telling returns the description of an entity that says most of what the
// others say too. The latest one is often about a single scene.
func (v *view) telling(i int) descriptionView {
	var all []descriptionView
	in := map[string]int{} // in how many descriptions a word is
	words := func(s string) []string {
		found := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) })
		slices.Sort(found)
		return slices.DeleteFunc(slices.Compact(found), func(w string) bool { return len(w) < 4 })
	}
	for _, l := range v.listed {
		if o, ok := v.owner[l.ID]; ok && o == i && l.Description != "" {
			all = append(all, descriptionView{l.Chapter, l.Description})
			for _, w := range words(l.Description) {
				in[w]++
			}
		}
	}
	var best descriptionView
	most := 0.0
	for _, s := range all {
		own := words(s.Text)
		sum := 0
		for _, w := range own {
			sum += in[w]
		}
		// The root keeps short descriptions from winning by a single word.
		if score := float64(sum) / math.Sqrt(float64(max(1, len(own)))); score > most {
			best, most = s, score
		}
	}
	return best
}

func (v *view) faction(i int) factionView {
	f := factionView{rowView: v.row(i), Fate: v.fate(i), Presence: v.presence(i)}
	s := v.state(i)
	places := v.places(i, false)
	if whole, ok := v.whole[i]; ok {
		ref := v.nameOf(whole)
		f.Whole = &ref
	}
	for _, p := range v.parts[i] {
		f.Parts = append(f.Parts, v.nameOf(p))
	}
	for _, p := range v.lost[i] {
		f.Lost = append(f.Lost, v.nameOf(p))
	}
	for _, stat := range s.Stats {
		if plain(stat.Attribute) == "members" && stat.About.Name == "" && !stat.Value.Claim() {
			f.Stated = stat.Value.Value
		}
	}
	ranks := make([]rankView, len(rankNames))
	var numbered []memberView
	stand := func(groups []fold.Group, of bool) {
		for _, g := range groups {
			if g.Type != "affiliation" {
				continue
			}
			for _, l := range g.Links {
				if l.To.Entity < 0 {
					continue
				}
				to := v.entities[l.To.Entity]
				ref := v.Link(l.To)
				switch {
				case bondOf(l.Label) == enmity:
					if to.Kind == "faction" && !slices.Contains(f.Enemies, ref) {
						f.Enemies = append(f.Enemies, ref)
					}
				case allied(l.Label):
					if to.Kind == "faction" && !slices.Contains(f.Allies, ref) {
						f.Allies = append(f.Allies, ref)
					}
				case of && v.member(l):
					m := memberView{refView: ref, Label: places[l.To.Entity], Claim: l.Claim, count: l.Count}
					state := v.state(l.To.Entity)
					m.Fate = v.fate(l.To.Entity)
					if points := state.Levels(); len(points) > 0 {
						m.Level, m.HasLevel = points[len(points)-1].Level, true
					}
					if m.HasLevel && (f.Highest == nil || m.Level > f.Highest.Level) {
						f.Highest = &m
					}
					f.Members++
					if ordinal(m.Label) > 0 {
						numbered = append(numbered, m)
						continue
					}
					at := &ranks[placeOf(m.Label)]
					at.Members = append(at.Members, m)
				}
			}
		}
	}
	stand(s.HeldBy, true)
	stand(s.Has, false)
	if len(numbered) > 0 {
		// All of them are named, because a number that is left out would seem not
		// to be stated.
		slices.SortStableFunc(numbered, func(x, y memberView) int { return cmp.Compare(ordinal(x.Label), ordinal(y.Label)) })
		f.Ranks = append(f.Ranks, rankView{Name: "By number", Members: numbered})
	}
	for n := range ranks {
		if len(ranks[n].Members) == 0 {
			continue
		}
		slices.SortStableFunc(ranks[n].Members, func(x, y memberView) int { return cmp.Compare(y.count, x.count) })
		if more := len(ranks[n].Members) - shownMembers; more > 0 {
			ranks[n].Members, ranks[n].More = ranks[n].Members[:shownMembers], more
		}
		ranks[n].Name, ranks[n].Leads = rankNames[n], n == 0
		f.Ranks = append(f.Ranks, ranks[n])
	}
	return f
}
