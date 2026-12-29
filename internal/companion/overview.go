package companion

import (
	"cmp"
	"net/url"
	"slices"
	"strings"

	"overgeared-codex/internal/codex"
	"overgeared-codex/internal/fold"
	"overgeared-codex/internal/names"
)

const (
	// fewEvents is how many events the overview of an entity shows as they are.
	// With more it shows the latest changes, and the events have a part of
	// their own.
	fewEvents = 8
	// shownNews is how many of the latest changes the overview names, and
	// newsOfOne how many of one type while there are others.
	shownNews = 5
	newsOfOne = 2
	// carriedLately is how many chapters back an item that somebody carries is
	// named.
	carriedLately = 100
	// openLinks is up to how many links the folds are open from the start.
	openLinks = 12
	// leadNames is how many names a closed fold gives away.
	leadNames = 4
	// leadAttributes is the same for a fold of values.
	leadAttributes = 6
)

// factView is a line of the overview: what is asked first about an entity.
type factView struct {
	Name  string
	Links []refView
	// Text is a fact without a link, and Note what qualifies it.
	Text  string
	Note  string
	Claim bool
	// All leads to the whole list if Links are the first of it, or is empty.
	All string
}

// foldView is a list that the reader opens. Closed, it shows its name, its
// size and the first of what it holds.
type foldView struct {
	Name string
	// ID is what an address can lead to, or empty.
	ID      string
	Count   int
	Lead    string
	Hint    string
	Open    bool
	Links   []fold.Link
	Inside  []insideRow
	Notes   []codex.Event
	Passing []codex.Event
	// Groups are the lists of a fold that holds several.
	Groups []foldView
}

// Few reports whether the overview shows the events themselves.
func (e *entityView) Few() bool { return e.Events <= fewEvents }

// linkNames names the links of a type to what an entity has.
func linkNames(kind string) string {
	switch kind {
	case "class":
		return "Classes"
	case "title":
		return "Titles"
	case "affiliation":
		return "Affiliations"
	case "quest":
		return "Quests"
	case "skill":
		return "Skills"
	}
	return "Items"
}

// partsOf returns the parts of the page of an entity that have something to
// show, and which of them the address asks for. A part that a chapter has
// nothing for gives way to the overview.
func (v *view) partsOf(e *entityView, asked string) (parts []choice, shown string) {
	for _, p := range []struct {
		value, label string
		has          bool
	}{
		{"", "Overview", true},
		{"life", "Life", e.Life != nil},
		{"rivals", "Rivals", e.Rivals != nil},
		{"hands", "Hands", e.Hands != nil},
		{"values", "Values", len(e.State.Stats) > 0 || len(e.State.Loose) > 0},
		{"has", map[bool]string{true: "Belongings", false: "Links"}[being(e.Entity.Kind)], len(e.Folds) > 0},
		{"ties", "Ties", e.Web != nil},
		{"events", "Events", !e.Few() || len(e.Descriptions) > 1},
	} {
		if !p.has {
			continue
		}
		if p.value == asked {
			shown = asked
		}
		q := url.Values{}
		if p.value != "" {
			q.Set("show", p.value)
		}
		parts = append(parts, choice{Label: p.label, Value: p.value, Address: withQuery(pageAt(v.Upto, "/entities/"+formatID(e.ID)), q)})
	}
	for i := range parts {
		parts[i].On = parts[i].Value == shown
	}
	return parts, shown
}

// outer returns what an entity is inside of, the nearest first.
func (v *view) outer(in map[int]int, i int) []refView {
	var all []refView
	for _, to := range names.Around(in, i) {
		all = append(all, v.nameOf(to))
	}
	return all
}

// facts returns the lines of the overview.
func (v *view) facts(i int, e *entityView) []factView {
	var all []factView
	names := func(name string, links []refView) {
		if len(links) > 0 {
			f := factView{Name: name, Links: links[:min(len(links), 3)]}
			if more := len(links) - len(f.Links); more > 0 {
				f.Note = "and " + formatID(int64(more)) + " more"
			}
			all = append(all, f)
		}
	}
	// untilEnd names what held until one side came to its end.
	untilEnd := func(name string, links []refView) {
		if names(name, links); len(links) > 0 {
			f := &all[len(all)-1]
			f.Note = strings.TrimPrefix(f.Note+", "+untilTheEnd, ", ")
		}
	}
	// whole leads from the last fact to the list that it is the start of.
	whole := func(id string, n int) {
		if n > 3 {
			all[len(all)-1].All = pageAt(v.Upto, "/entities/"+formatID(e.ID)+"?show=has#"+id)
		}
	}
	// lies names what it lies in and what lies in it.
	lies := func() {
		if _, ok := v.lies[i]; ok {
			names("Lies in", v.outer(v.laid, i))
		} else {
			untilEnd("Lies in", v.outer(v.laid, i))
		}
		var inside []refView
		for _, j := range v.within(v.laid, i) {
			inside = append(inside, v.nameOf(j))
		}
		names("In it", inside)
		whole("inside", len(inside))
	}
	// parts names what belongs to it, and what did until its end.
	parts := func() {
		var now, lost []refView
		for _, p := range v.parts[i] {
			now = append(now, v.nameOf(p))
		}
		for _, p := range v.lost[i] {
			lost = append(lost, v.nameOf(p))
		}
		names("Parts", now)
		whole("parts", len(now))
		untilEnd("Parts", lost)
	}
	switch {
	case being(e.Entity.Kind):
		if l, ok := latest(e.State.Has, "class"); ok && (e.Intro == nil || e.Intro.Class.Text == "") {
			all = append(all, factView{Name: "Class", Links: []refView{v.Link(l.To)}, Claim: l.Claim})
		}
		if sides := v.sides(i); len(sides) > 0 && (e.Intro == nil || e.Intro.Side.Text == "") {
			all = append(all, factView{Name: "Faction", Links: []refView{v.Link(sides[0].To)}, Note: v.places(i, true)[sides[0].To.Entity], Claim: sides[0].Claim})
		}
		if items := v.carried(e.State); len(items) > 0 {
			all = append(all, factView{Name: "Carries", Links: items})
		}
		names("Titles", v.foremostTitles(e.State))
	case e.Entity.Kind == "faction":
		lies()
		f := v.faction(i)
		if f.Whole != nil {
			names("Part of", []refView{*f.Whole})
		}
		for _, rank := range f.Ranks {
			if rank.Leads {
				var leads []refView
				for _, m := range rank.Members {
					leads = append(leads, m.refView)
				}
				names("Led by", leads)
			}
		}
		if f.Members > 0 {
			e.People = f.Members
			if f.Highest != nil {
				all = append(all, factView{Name: "Highest level", Links: []refView{f.Highest.refView}, Note: formatID(int64(f.Highest.Level))})
			}
		}
		parts()
		names("With", f.Allies)
		names("Against", f.Enemies)
	case e.Holders == nil:
		lies()
		names("Belongs to", v.outer(v.whole, i))
		parts()
		for _, g := range e.State.HeldBy {
			var links []refView
			for _, l := range g.Links {
				links = append(links, v.Link(l.To))
			}
			name := "Held by"
			if g.Type == "affiliation" {
				name = "Tied to it"
			}
			names(name, links)
		}
	}
	return all
}

// foremostTitles returns the titles of somebody that the chapters state most,
// without those that only characters claim.
func (v *view) foremostTitles(s fold.State) []refView {
	var titles []fold.Link
	for _, g := range s.Has {
		if g.Type == "title" {
			titles = slices.DeleteFunc(slices.Clone(g.Links), func(l fold.Link) bool { return l.Claim })
		}
	}
	slices.SortStableFunc(titles, func(x, y fold.Link) int { return cmp.Compare(y.Count, x.Count) })
	var refs []refView
	for _, l := range titles {
		refs = append(refs, v.Link(l.To))
	}
	return refs
}

// carried returns the items of somebody that the chapters state most, of those
// that the last chapters name.
func (v *view) carried(s fold.State) []refView {
	var items []fold.Link
	for _, g := range s.Has {
		if g.Type != "item" {
			continue
		}
		for _, l := range g.Links {
			if l.Last > v.Upto-carriedLately && !l.Claim {
				items = append(items, l)
			}
		}
	}
	slices.SortStableFunc(items, func(x, y fold.Link) int { return cmp.Compare(y.Count, x.Count) })
	var refs []refView
	for _, l := range items[:min(len(items), 3)] {
		refs = append(refs, v.Link(l.To))
	}
	return refs
}

// news returns the latest events that changed something about an entity, the
// last first: fights that somebody won, states, new levels, and links that
// begin or end.
func (v *view) news(i int, entries []entryView) []eventView {
	told := map[int64]bool{}
	for _, e := range entries {
		if e.Main() || e.Sort == "states" && !e.Claim && !e.Past {
			told[e.Event] = true
		}
	}
	turns, levels := v.turns(), v.newLevels(i)
	levelled := 0 // the chapter of the level taken last
	of := map[string]int{}
	var first, rest []codex.Event
	for _, e := range slices.Backward(v.eventsOf(i)) {
		if len(first) == shownNews {
			break
		}
		if e.Doubtful() || e.Time != "now" || e.Temporary != "" || e.Source == "speech" {
			continue
		}
		switch {
		case told[e.ID]:
		case slices.Contains([]string{"item", "skill", "quest"}, e.Type) && turns[e.ID]:
		case levels[e.ID] && levelled != e.Chapter:
			levelled = e.Chapter
		default:
			continue
		}
		if of[e.Type]++; of[e.Type] > newsOfOne {
			rest = append(rest, e)
		} else {
			first = append(first, e)
		}
	}
	all := append(first, rest[:min(len(rest), shownNews-len(first))]...)
	slices.SortFunc(all, func(x, y codex.Event) int { return cmp.Compare(y.ID, x.ID) })
	var news []eventView
	for _, e := range all {
		news = append(news, v.event(e))
	}
	return news
}

// folds returns what is linked to an entity as lists to open.
func (v *view) folds(e *entityView) []foldView {
	s := e.State
	var all []foldView
	total := 0
	add := func(f foldView) {
		if f.Count > 0 {
			total += f.Count
			all = append(all, f)
		}
	}
	links := func(name, id string, links []fold.Link) foldView {
		var lead []string
		for _, l := range links[:min(len(links), leadNames)] {
			lead = append(lead, v.Link(l.To).Text)
		}
		return foldView{Name: name, ID: id, Count: len(links), Lead: strings.Join(lead, ", "), Links: links}
	}
	events := func(events []codex.Event) string {
		if len(events) == 0 {
			return ""
		}
		return cmp.Or(events[0].Summary, events[0].Label)
	}
	heading := func(kind string) string {
		if kind == "affiliation" && being(e.Entity.Kind) {
			return "Who is tied to them"
		}
		return v.HeldBy(kind)
	}
	heldBy := func() {
		for _, g := range s.HeldBy {
			id := ""
			if g.Type == e.Entity.Kind {
				id = "held"
			}
			add(links(heading(g.Type), id, g.Links))
		}
	}
	if names.Links(e.Entity.Kind) {
		for _, f := range v.insideFolds(v.owner[e.ID]) {
			add(f)
		}
	}
	if !being(e.Entity.Kind) {
		add(foldView{Name: "What it does", Count: len(s.Does), Lead: events(s.Does), Notes: s.Does})
		heldBy()
	}
	for _, g := range s.Has {
		f := links(linkNames(g.Type), "", g.Links)
		if g.Type == "item" && !v.Endings {
			f.Hint = "Items that were used up or lost are listed too. The sentence tells."
		}
		add(f)
	}
	add(foldView{Name: "Changes of state", Count: len(s.Status), Lead: events(s.Status), Notes: s.Status})
	add(foldView{Name: "Only during a passing state", Count: len(s.Passing), Lead: events(s.Passing), Passing: s.Passing})
	if being(e.Entity.Kind) {
		heldBy()
	}
	over := foldView{Name: "No longer"}
	for _, g := range s.Had {
		over.Groups = append(over.Groups, links(linkNames(g.Type), "", g.Links))
	}
	for _, g := range s.HadBy {
		over.Groups = append(over.Groups, links(heading(g.Type), "", g.Links))
	}
	var lead []string
	for _, g := range over.Groups {
		over.Count += g.Count
		lead = append(lead, g.Name)
	}
	over.Lead = strings.Join(lead, ", ")
	add(over)
	for i := range all {
		all[i].Open = len(all) == 1 || total <= openLinks
	}
	return all
}

// leading names the first of what is inside of something.
func leading(all []insideRow) string {
	var lead []string
	for _, row := range all[:min(len(all), leadNames)] {
		lead = append(lead, row.Text)
	}
	return strings.Join(lead, ", ")
}

// attributes names the first attributes of a list, each once.
func attributes(stats []fold.Stat) string {
	var names []string
	for _, s := range stats {
		if !slices.Contains(names, s.Attribute) {
			names = append(names, s.Attribute)
		}
		if len(names) == leadAttributes {
			break
		}
	}
	return strings.Join(names, ", ")
}
