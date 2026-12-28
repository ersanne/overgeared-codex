package companion

import (
	"cmp"
	"net/url"
	"slices"
	"strconv"

	"overgeared-codex/internal/fold"
)

// lifeView is the life of a character or a monster, in lanes that share the
// chapters from the first to the one of the page. A place in a lane is a share
// of its width in percent, so the lanes fit any width and their text keeps its
// size.
type lifeView struct {
	// Rules are the round chapters at which a line crosses all lanes.
	Rules []axisLabel
	// Levels is nil for fewer than two stated levels, and Bouts without a
	// fight that somebody won.
	Levels *lifeLevels
	Bouts  *lifeBouts
	// Fates are the deaths and returns, in the order of the novel.
	Fates []lifeFate
	Lanes []lifeLane
}

type lifeLevels struct {
	*chartView
	Marks []courseMark
}

// Dots reports whether the marks are few enough to be drawn one by one.
func (l *lifeLevels) Dots() bool { return len(l.Marks) <= 40 }

// Returns reports whether somebody came back.
func (l *lifeView) Returns() bool {
	return slices.ContainsFunc(l.Fates, func(f lifeFate) bool { return f.Back })
}

// lifeBouts are the decided fights in columns over the chapters, which are
// those of the presence.
type lifeBouts struct {
	Width   int
	Columns []boutColumn
}

type boutColumn struct {
	X         int
	Won, Lost int
	// Up and Down are how high the two parts are, in percent of the lane, and
	// Top is where the upper one starts.
	Up, Down, Top float64
	From, To      int
	Address       string
}

type lifeFate struct {
	X       float64
	Word    string
	Chapter int
	Event   int64
	// Back is true for a return.
	Back bool
}

// lifeLane holds what somebody had over the chapters: a kind of thing, with a
// row for each.
type lifeLane struct {
	Name   string
	Class  string
	Spans  []lifeSpan
	Height int
	// More is how many are left out, because the chapters state them less.
	More int
}

// lifeSpan is one thing that somebody had, from the first chapter that states
// it. It is certain up to the last one, and holds from then on unless a chapter
// ends it.
type lifeSpan struct {
	refView
	Tint        string
	Claim       bool
	Ended       bool
	First, Last int
	Count       int
	X, To       float64
	// Row is the top of its row.
	Row int
	// Before is true if the name stands before the start and not after it.
	Before bool
	Short  string
}

const (
	spanRow = 26
	// spanName is the longest name of a span, and spanRune about the width of
	// a letter of it, in percent of the lane on a phone.
	spanName = 30
	spanRune = 2.2
	// levelLane is how high the lane of the levels is.
	levelLane = 200
)

// lifeLanes are the kinds of things that have a lane, with how many rows.
var lifeLanes = []struct {
	kind, name, class string
	most              int
}{
	{"class", "Classes", "classes", 6},
	{"title", "Titles", "titles", 6},
	{"affiliation", "Factions", "sides", 6},
	{"item", "Items", "items", 10},
}

// life returns the lanes of an entity, or nil if the chapters say nothing for
// one.
func (v *view) life(i int, s fold.State, entries []entryView) *lifeView {
	if v.Upto < 2 {
		return nil
	}
	id := v.entities[i].Mentions[0]
	l := &lifeView{Levels: v.lifeLevels(v.entities[i].Name, s.Levels()), Bouts: v.lifeBouts(id, entries)}
	axis := v.lifeAxis()
	for _, e := range entries {
		// A death from before the chapters has no place on them.
		if e.Sort != "deaths" || e.Claim || e.Past || e.Subject.ID != id {
			continue
		}
		l.Fates = append(l.Fates, lifeFate{X: axis.X(e.Chapter), Word: e.Word, Chapter: e.Chapter, Event: e.Event,
			Back: slices.Contains(aliveWords, plain(e.Word))})
	}
	for _, kind := range lifeLanes {
		if lane := v.lifeLane(s, kind.kind, kind.most); len(lane.Spans) > 0 {
			lane.Name, lane.Class = kind.name, kind.class
			l.Lanes = append(l.Lanes, lane)
		}
	}
	if l.Levels == nil && l.Bouts == nil && l.Fates == nil && l.Lanes == nil {
		return nil
	}
	for _, label := range scale(v.Upto) {
		if label.Anchor == "middle" {
			l.Rules = append(l.Rules, label)
		}
	}
	return l
}

// lifeAxis places chapters in percent.
func (v *view) lifeAxis() *chartView { return &chartView{W: 100, Right: 100, from: 1, to: v.Upto} }

func (v *view) lifeLevels(name string, points []pointView) *lifeLevels {
	if len(points) < 2 {
		return nil
	}
	t := &timelineView{From: 1, To: v.Upto, View: v.Upto, Max: 1, Missing: v.Missing, Series: []seriesView{{Name: name, Points: points}}}
	for _, p := range points {
		t.Max = max(t.Max, p.Level)
	}
	l := &lifeLevels{chartView: t.chart(1000, levelLane, padding{top: 14, bottom: 6})}
	l.Steps = slices.DeleteFunc(l.steps(t), func(s stepLabel) bool { return s.X > 0.86*l.W })
	for i, p := range points {
		end := l.Right
		if i+1 < len(points) {
			end = l.X(points[i+1].Chapter)
		}
		width := max(6, round(end-l.X(p.Chapter)))
		l.Marks = append(l.Marks, courseMark{X: min(l.X(p.Chapter), l.Right-width), Y: l.Y(p.Level), Width: width, Level: p.Level, Chapter: p.Chapter, Event: p.Event})
	}
	return l
}

func (v *view) lifeBouts(id int64, entries []entryView) *lifeBouts {
	size := binSize(v.Upto)
	b := &lifeBouts{Width: (v.Upto + size - 1) / size}
	won, lost := make([]int, b.Width), make([]int, b.Width)
	most := 0
	for _, e := range entries {
		if e.Fight == nil || e.Again || e.Fight.Outcome != "won" {
			continue
		}
		bin := (e.Chapter - 1) / size
		if e.Fight.First.ID == id {
			won[bin]++
		}
		if e.Fight.Second.ID == id {
			lost[bin]++
		}
		most = max(most, won[bin], lost[bin])
	}
	if most == 0 {
		return nil
	}
	for bin := range won {
		if won[bin]+lost[bin] == 0 {
			continue
		}
		c := boutColumn{X: bin, Won: won[bin], Lost: lost[bin], From: bin*size + 1, To: min(v.Upto, (bin+1)*size)}
		// Both parts share the scale, so that three won are as high as three lost.
		c.Up, c.Down = round(49*float64(c.Won)/float64(most)), round(49*float64(c.Lost)/float64(most))
		c.Top = round(50 - c.Up)
		q := url.Values{"show": {"fights"}, "who": {formatID(id)}}
		if c.To < v.Upto {
			q.Set("before", strconv.Itoa(c.To+1))
		}
		c.Address = withQuery(pageAt(v.Upto, "/chronicle"), q) + "#entries"
		b.Columns = append(b.Columns, c)
	}
	return b
}

// lifeLane returns the things of a kind that the chapters state most, in the
// order in which they came.
func (v *view) lifeLane(s fold.State, kind string, most int) lifeLane {
	var links []fold.Link
	for _, g := range s.Has {
		if g.Type == kind {
			links = append(links, g.Links...)
		}
	}
	for _, g := range s.Had {
		if g.Type == kind {
			for _, l := range g.Links {
				// The others are only told as something from before, so their
				// chapters do not say when they were true.
				if l.Ended != "" {
					links = append(links, l)
				}
			}
		}
	}
	if kind == "affiliation" {
		links = slices.DeleteFunc(links, func(l fold.Link) bool {
			return l.To.Entity < 0 || v.entities[l.To.Entity].Kind != "faction" || bondOf(l.Label) == enmity
		})
	}
	slices.SortStableFunc(links, func(x, y fold.Link) int { return cmp.Or(cmp.Compare(y.Count, x.Count), cmp.Compare(x.First, y.First)) })
	lane := lifeLane{More: max(0, len(links)-most)}
	links = links[:min(len(links), most)]
	slices.SortStableFunc(links, func(x, y fold.Link) int { return cmp.Or(cmp.Compare(x.First, y.First), cmp.Compare(y.Last, x.Last)) })
	axis := v.lifeAxis()
	for n, l := range links {
		span := lifeSpan{refView: v.Link(l.To), Claim: l.Claim, Ended: l.Ended != "", First: l.First, Last: l.Last, Count: l.Count,
			X: axis.X(l.First), To: axis.X(l.Last), Row: n * spanRow}
		span.Short = shortened(span.Text, spanName)
		if width := float64(len([]rune(span.Short))) * spanRune; span.X+width > 97 {
			span.Before = span.X > 100-span.X
		}
		if kind == "item" && l.To.Entity >= 0 {
			span.Tint = ratingOf(ratingStated(v.state(l.To.Entity)))
		}
		lane.Spans = append(lane.Spans, span)
	}
	lane.Height = len(links) * spanRow
	return lane
}

// ratingStated returns the rating of an item as the chapters word it, or an
// empty string.
func ratingStated(s fold.State) string {
	if sheet := sheetOf("item", s.Stats); sheet.Rating != nil {
		return sheet.Rating.Value.Value
	}
	return ""
}
