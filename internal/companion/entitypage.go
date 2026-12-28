package companion

import (
	"cmp"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"overgeared-codex/internal/codex"
	"overgeared-codex/internal/fold"
	"overgeared-codex/internal/textmatch"
)

const (
	// eventChapters is how many chapters with events an entity page lists at once.
	eventChapters = 20
	// openEvents is up to how many events all of them stand open. With more,
	// only the latest chapter does.
	openEvents = 25
)

// firstOf returns the first n elements of a slice, and restOf the others.
func firstOf(n int, list any) any {
	v := reflect.ValueOf(list)
	return v.Slice(0, min(n, v.Len())).Interface()
}

func restOf(n int, list any) any {
	v := reflect.ValueOf(list)
	return v.Slice(min(n, v.Len()), v.Len()).Interface()
}

// levelNow is the level that the head of an entity page shows.
type levelNow struct {
	fold.Stat
	// Exact is true if the value is a plain number stated as fact.
	Exact bool
}

// headLevel returns the level of an entity of a kind. In words it says something
// about somebody or a skill, and nothing about a faction or a place.
func headLevel(kind string, s fold.State) *levelNow {
	stat := s.Level()
	if stat == nil {
		return nil
	}
	_, exact := stat.Value.Exact()
	if !exact && !being(kind) && kind != "skill" {
		return nil
	}
	return &levelNow{*stat, exact}
}

// mergeSame puts the links of a group that have the same name into one. A
// chapter's mention that was not matched to an entity names its link without
// being one, so a group can hold a name both with and without an entity.
// Entities that share a name stay apart, and so does the unmatched name then,
// because it fits either. name returns what a link is listed as.
func mergeSame(groups []fold.Group, name func(fold.Ref) string) []fold.Group {
	all := make([]fold.Group, len(groups))
	for i, g := range groups {
		entities := map[string]map[int]bool{}
		for _, l := range g.Links {
			key := plain(name(l.To))
			if entities[key] == nil {
				entities[key] = map[int]bool{}
			}
			if l.To.Entity >= 0 {
				entities[key][l.To.Entity] = true
			}
		}
		at := map[string]int{}
		var links []fold.Link
		for _, l := range g.Links {
			key := plain(name(l.To))
			if len(entities[key]) > 1 && l.To.Entity >= 0 {
				key += "\n" + strconv.Itoa(l.To.Entity)
			}
			n, ok := at[key]
			if !ok {
				at[key] = len(links)
				links = append(links, l)
				continue
			}
			links[n] = joined(links[n], l)
		}
		slices.SortStableFunc(links, func(x, y fold.Link) int {
			return cmp.Or(cmp.Compare(y.Last, x.Last), cmp.Compare(y.Count, x.Count))
		})
		all[i] = fold.Group{Type: g.Type, Links: links}
	}
	return all
}

// joined is one link for two that name the same thing.
func joined(a, b fold.Link) fold.Link {
	later := cmp.Or(cmp.Compare(b.Latest.Chapter, a.Latest.Chapter), cmp.Compare(b.Latest.ID, a.Latest.ID)) > 0
	if later {
		a.Latest, a.Ended = b.Latest, b.Ended
		a.Label = cmp.Or(b.Label, a.Label)
	}
	if b.To.Entity >= 0 && a.To.Entity < 0 || b.To.Entity < 0 && a.To.Entity < 0 && later {
		a.To = b.To
	}
	a.First, a.Last = min(a.First, b.First), max(a.Last, b.Last)
	a.Count += b.Count
	a.Claim = a.Claim && b.Claim
	return a
}

// merged is a state whose links list every name once in its group.
func (v *view) merged(s fold.State) fold.State {
	name := func(r fold.Ref) string { return v.Link(r).Text }
	s.Has, s.Had = mergeSame(s.Has, name), mergeSame(s.Had, name)
	s.HeldBy, s.HadBy = mergeSame(s.HeldBy, name), mergeSame(s.HadBy, name)
	return s
}

// shownHolders is how many holders of a thing the head of its page names.
const shownHolders = 3

// holders are who has an item, a skill, a class or a title.
type holders struct {
	Shown []fold.Link
	More  int
}

func headHolders(kind string, s fold.State) *holders {
	if !slices.Contains([]string{"item", "skill", "class", "title"}, kind) {
		return nil
	}
	for _, g := range s.HeldBy {
		if g.Type == kind {
			n := min(shownHolders, len(g.Links))
			return &holders{g.Links[:n], len(g.Links) - n}
		}
	}
	return nil
}

// being reports whether things of a kind live and act.
func being(kind string) bool { return kind == "character" || kind == "monster" }

// withoutEffects is a state whose values are what the entity has: the amounts
// of which no value is stated, such as the damage of a hit, are listed with the
// changes.
func withoutEffects(s fold.State) fold.State {
	var stats []fold.Stat
	loose := slices.Clone(s.Loose)
	for _, stat := range s.Stats {
		if stat.Value.Effect {
			loose = append(loose, stat)
		} else {
			stats = append(stats, stat)
		}
	}
	s.Stats, s.Loose = stats, loose
	return s
}

// coreAttributes lead the status window, in this order.
var coreAttributes = []string{"level", "health", "mana", "strength", "stamina", "agility", "dexterity", "intelligence"}

// coreShown bounds the status window. Further numbers are listed with the
// other values.
const coreShown = 12

// valueSheet arranges the values of an entity by its kind.
type valueSheet struct {
	// Window is true for an item or a skill, whose values are shown as its
	// window, with the stated rating in the head of it. Tint names the colour
	// of a rating whose word has one, and is empty otherwise.
	Window bool
	Rating *fold.Stat
	Tint   string
	// Core are the plain numbers of a character or a monster.
	Core []fold.Stat
	// Rest are all other values.
	Rest []fold.Stat
	// Versions are the values of a skill that one owner's version has, the
	// version with the latest statement first.
	Versions []skillVersion
}

// skillVersion is a skill as one of its owners has it.
type skillVersion struct {
	Owner fold.Ref
	Stats []fold.Stat
}

// latest is the last chapter that states a value of the version.
func (v skillVersion) latest() int {
	last := 0
	for _, stat := range v.Stats {
		last = max(last, stat.History[len(stat.History)-1].Chapter)
	}
	return last
}

// add puts a value with those of the same owner.
func (s *valueSheet) add(stat fold.Stat) {
	owner := stat.Owner
	i := slices.IndexFunc(s.Versions, func(v skillVersion) bool {
		return v.Owner.Entity == owner.Entity && (owner.Entity >= 0 || plain(v.Owner.Name) == plain(owner.Name))
	})
	if i < 0 {
		i = len(s.Versions)
		s.Versions = append(s.Versions, skillVersion{Owner: owner})
	}
	// The heading of the version names the owner.
	stat.Owner = fold.Ref{Entity: -1}
	s.Versions[i].Stats = append(s.Versions[i].Stats, stat)
}

func sheetOf(kind string, stats []fold.Stat) valueSheet {
	var s valueSheet
	switch kind {
	case "item", "skill":
		s.Window = len(stats) > 0
		for _, stat := range stats {
			if stat.Owner.Name != "" {
				s.add(stat)
				continue
			}
			if s.Rating == nil && stat.About.Name == "" && slices.Contains([]string{"rating", "grade", "rarity"}, plain(stat.Attribute)) {
				stat.Value.Value = fold.Rating(stat.Value.Value)
				s.Rating, s.Tint = &stat, ratingOf(stat.Value.Value)
				continue
			}
			s.Rest = append(s.Rest, stat)
		}
		slices.SortStableFunc(s.Versions, func(x, y skillVersion) int { return cmp.Compare(y.latest(), x.latest()) })
	case "character", "monster":
		rank := func(stat fold.Stat) int {
			if i := slices.Index(coreAttributes, plain(stat.Attribute)); i >= 0 {
				return i
			}
			return len(coreAttributes)
		}
		var numbers []fold.Stat
		for _, stat := range stats {
			if stat.About.Name == "" && plainNumber.MatchString(strings.TrimSpace(stat.Value.Value)) {
				numbers = append(numbers, stat)
			} else {
				s.Rest = append(s.Rest, stat)
			}
		}
		slices.SortStableFunc(numbers, func(x, y fold.Stat) int { return cmp.Compare(rank(x), rank(y)) })
		n := min(coreShown, len(numbers))
		s.Core, s.Rest = numbers[:n], append(slices.Clip(numbers[n:]), s.Rest...)
	default:
		s.Rest = stats
	}
	return s
}

// pageOfChapters returns the latest chapters with events before the chapter
// named by before, or the latest of all if it is 0, the newest first. The
// chapters are in the order of the novel. earlier and later are the addresses
// of the neighbouring pages, or empty.
func pageOfChapters(chapters []chapterEvents, before int, address func(before int) string) (shown []chapterEvents, earlier, later string) {
	end := len(chapters)
	if before > 0 {
		end, _ = slices.BinarySearchFunc(chapters, before, func(c chapterEvents, n int) int { return cmp.Compare(c.Number, n) })
	}
	start := max(0, end-eventChapters)
	if start > 0 {
		earlier = address(chapters[start].Number)
	}
	if end < len(chapters) {
		next := 0
		if end+eventChapters < len(chapters) {
			next = chapters[end+eventChapters].Number
		}
		later = address(next)
	}
	shown = slices.Clone(chapters[start:end])
	slices.Reverse(shown)
	return shown, earlier, later
}

// levelChart is the chart of the levels of one entity, from the first chapter
// that states one to the chapter of the page.
type levelChart struct {
	*chartView
	// Marks are the stated levels, each with the part of the chart that leads
	// to its statement.
	Marks []courseMark
	// From and To are the chapters at the edges.
	From, To int
	// Latest is the level stated last.
	Latest int
}

type courseMark struct {
	X, Y, Width float64
	Level       int
	Chapter     int
	Event       int64
}

// levelCharts draws the levels for a desktop and for a phone. It returns nil
// for fewer than two points, which make no course.
func (v *view) levelCharts(name string, points []pointView) (wide, narrow *levelChart) {
	if len(points) < 2 {
		return nil, nil
	}
	t := &timelineView{From: points[0].Chapter, To: v.Upto, View: v.Upto, Max: 1,
		Series: []seriesView{{Name: name, Points: points}}}
	for _, p := range points {
		t.Max = max(t.Max, p.Level)
	}
	first, _ := slices.BinarySearch(v.Missing, t.From)
	t.Missing = v.Missing[first:]

	draw := func(w, h, apart float64) *levelChart {
		c := &levelChart{chartView: t.chart(w, h, padding{left: 40, right: 8, top: 34, bottom: 28}),
			From: t.From, To: t.To, Latest: points[len(points)-1].Level}
		// The numbers of the chapters at the edges are always written.
		c.Labels = slices.DeleteFunc(c.Labels, func(l axisLabel) bool { return l.X < c.Left+apart || l.X > c.Right-apart })
		for i, p := range points {
			m := courseMark{X: c.X(p.Chapter), Y: c.Y(p.Level), Level: p.Level, Chapter: p.Chapter, Event: p.Event}
			end := c.Right
			if i+1 < len(points) {
				end = c.X(points[i+1].Chapter)
			}
			m.Width = max(10, round(end-m.X))
			c.Marks = append(c.Marks, m)
		}
		return c
	}
	wide, narrow = draw(1200, 210, 70), draw(380, 200, 48)
	wide.Steps = wide.steps(t)
	// The last level is written at the end of the line.
	wide.Steps = slices.DeleteFunc(wide.Steps, func(s stepLabel) bool { return math.Abs(s.X-wide.Right) < 80 })
	return wide, narrow
}

// Dots reports whether the marks are few enough to be drawn one by one.
func (c *levelChart) Dots() bool { return len(c.Marks) <= 40 }

// HitX keeps the part of the last mark inside the chart.
func (c *levelChart) HitX(m courseMark) float64 { return min(m.X, round(c.Right-m.Width)) }

// PlotHeight is how high the drawing of the levels is.
func (c *levelChart) PlotHeight() float64 { return round(c.Bottom - c.Top) }

// sheet returns what every part of the page of an entity needs.
func (v *view) sheet(i int, entries []entryView) *entityView {
	e := &entityView{rowView: v.row(i), State: v.merged(v.state(i))}
	e.Events = len(v.eventsOf(i))
	e.Holders = headHolders(e.Entity.Kind, e.State)
	e.Presence, e.Web, e.Record = v.presence(i), v.web(i, e.State), v.record(e.ID, entries)
	if being(e.Entity.Kind) {
		// What a hit or a potion does says nothing about how somebody is.
		e.State = withoutEffects(e.State)
		e.Fate = v.fate(i)
		e.Life = v.life(i, e.State, entries)
		e.Rivals = v.rivals(i, entries)
	}
	e.Hands = v.hands(i)
	// Without its sentence such an event says nothing beyond its values.
	e.State.Does = slices.DeleteFunc(slices.Clone(e.State.Does), func(e codex.Event) bool { return e.Summary == "" })
	e.Sheet = sheetOf(e.Entity.Kind, e.State.Stats)
	e.Comparable = v.comparable(i)
	e.Level = headLevel(e.Entity.Kind, e.State)
	e.Levels = e.State.Levels()
	if e.Life == nil {
		e.Wide, e.Narrow = v.levelCharts(e.Entity.Name, e.Levels)
	}
	if e.Entity.Kind == "character" && len(e.Levels) > 0 {
		e.Follow = v.Following(e.ID)
	}
	return e
}

// overview adds what is asked first about an entity.
func (v *view) overview(i int, e *entityView, entries []entryView) {
	e.About = v.telling(i)
	if being(e.Entity.Kind) {
		e.Intro = v.intro(i, e.State)
	}
	e.Facts = v.facts(i, e)
	if !e.Few() {
		e.News = v.news(i, entries)
	}
	switch {
	case e.Entity.Kind == "item":
		e.Telling = v.item(i).Values
	case !being(e.Entity.Kind):
		for _, stat := range e.Sheet.Rest {
			// See headLevel for a level in words.
			words := e.Level == nil && textmatch.Normalize(stat.Attribute) == "level"
			if !words && len(e.Facts)+len(e.Telling) < windowValues {
				e.Telling = append(e.Telling, stat)
			}
		}
	}
}

// brief returns the overview of an entity as a list shows it beside its rows,
// with the ways to the parts of its page.
func (v *view) brief(i int) *entityView {
	entries := v.entries()
	e := v.sheet(i, entries)
	e.Folds = v.folds(e)
	e.Parts, _ = v.partsOf(e, "")
	v.overview(i, e, entries)
	return e
}

// Size says how much room the name of an entity takes in a head.
func (r rowView) Size() string {
	switch n := len([]rune(r.Entity.Name)); {
	case n > 30:
		return "longest"
	case n > 18:
		return "longer"
	case n > 10:
		return "long"
	}
	return "short"
}
