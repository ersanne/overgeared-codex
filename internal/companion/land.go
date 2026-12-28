package companion

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
)

// The scenes of the land. On the home page and on the first page of somebody
// it fills the screen, and behind the windows of the other pages it is a low
// horizon.
const (
	homeScene   = "home"
	personScene = "person"
	thingScene  = "thing"
	gateScene   = "gate"
	lowScene    = "low"
)

const (
	// landUnits is the width and the height of the drawing of the ridges, which
	// is stretched to the screen.
	landUnits = 1000
	// labelShare is the least width of a stretch of a ridge that carries a name,
	// and labelRoom how far it has to stand above those in front of it, both as
	// shares of the land.
	labelShare = 0.14
	labelRoom  = 0.09
	// brightDay is the day from which on the sky at the sun is bright.
	brightDay = 0.55
	// landHigh is about how many pixels the ridge of a person is high, by which
	// the levels beside it keep clear of the line.
	landHigh = 380
)

// landView is the land that every page stands on: the levels of the followed
// characters as ridges over the chapters read, the sun and the flag at the
// chapter that the page shows.
type landView struct {
	Scene string
	*timelineView
	*chartView
	// Day is how far the chapter shown is on the way to the bookmark, from 0 to
	// 1. The sky brightens with it. SunY is how high the sun stands, in percent.
	Day, SunY float64
	// At is where the chapter shown is, in percent, and Top how high the ridge in
	// front is there.
	At, Top float64
	// Backs are the ridges behind, the farthest first, and Hero is the one in
	// front, or nil if nobody has a level.
	Backs []ridge
	Hero  *ridge
	// Falls are the lights below the edge of the hero, which are the brighter the
	// more chapters name them.
	Falls []fall
	// Marks are levels of the hero to write beside the edge.
	Marks []landMark
	// Number is what is written large beside the flag, with the word above it.
	// Live is true if it is the level of the hero.
	Word, Number string
	WordID       int64
	Live         bool
	// Low is true if the ridge ends so low that the number stands above it.
	Low bool
	// Page is where the chapter of a chapter page is, in percent, or -1.
	Page float64
	// Numbers are the chapters below the ground, those of a phone marked.
	Numbers []landNumber
}

type ridge struct {
	chartLine
	// Tone is the shade of a ridge behind, 1 for the farthest.
	Tone int
	// NameX and NameY place its name, in percent. It has none without room.
	Named        bool
	NameX, NameY float64
	NameLevel    int
}

type fall struct {
	X, Y, Width, Height float64
	Shade               int
}

type landMark struct {
	X, Y, TextY    float64
	Level, Chapter int
	Event          int64
	Linked         bool
}

type landNumber struct {
	X       float64
	Chapter int
	Few     bool
}

// Scene says how the page shows the land.
func (v *view) Scene() string {
	switch {
	case v.Upto == 0 || v.Timeline == nil:
		return gateScene
	case v.Home != nil:
		return homeScene
	case v.Entity != nil && v.Entity.Show == "" && v.Timeline.Own:
		return personScene
	case v.Entity != nil && v.Entity.Show == "":
		return thingScene
	}
	return lowScene
}

// share is a place in the drawing in percent.
func share(units float64) float64 { return round(units / landUnits * 100) }

// Land returns the land of the page.
func (v *view) Land() *landView {
	l := &landView{Scene: v.Scene(), Page: -1, Day: 1, At: 100, Top: 100}
	if l.Scene == gateScene {
		l.SunY = 52
		return l
	}
	t := *v.Timeline
	if l.Scene != homeScene && len(t.Series) > 0 {
		// The others have their place on the home page.
		t.Series, t.Max = t.Series[:1], 1
		for _, p := range t.Series[0].Points {
			t.Max = max(t.Max, p.Level)
		}
	}
	if l.Scene == thingScene {
		t.Series = nil
	}
	l.timelineView, l.chartView = v.Timeline, t.chart(landUnits, landUnits, padding{})
	l.At = share(l.Cursor)
	if t.To > t.From {
		l.Day = round(100*float64(t.View-t.From)/float64(t.To-t.From)) / 100
	}
	// static/timeline.js moves the sun by the same numbers. Beside a name it stays
	// lower, because the parts of the page stand where it would rise to.
	switch l.Scene {
	case homeScene:
		l.SunY = round(66 - 14*l.Day)
	case lowScene:
		l.SunY = 95
	default:
		l.SunY = round(74 - 8*l.Day)
	}
	l.number()
	if v.Chapter != nil && v.Chapter.Number < v.Upto {
		l.Page = share(l.X(v.Chapter.Number))
	}
	if l.Scene == thingScene {
		v.landOfThing(l)
		return l
	}
	if len(l.Lines) == 0 {
		return l
	}
	l.Hero = &ridge{chartLine: l.Lines[0]}
	l.Hero.Path, l.Hero.Lost = l.path(t.Series[0].Points), ""
	if l.Hero.Stated {
		l.Top = share(l.Hero.DotY)
		l.Word, l.WordID, l.Number, l.Live = l.Hero.Name, l.Hero.ID, strconv.Itoa(l.Hero.Level), true
		if l.Scene == personScene {
			l.Word, l.WordID = "Level", 0
		}
	}
	l.Low = l.Top > 68
	if i, ok := v.owner[l.Hero.ID]; ok && l.Hero.ID != 0 {
		named, size := v.stretches(i)
		l.fall(named, size, func(from, to int) float64 {
			highest := 0
			for _, p := range t.Series[0].Points {
				if p.Chapter <= to {
					if p.Chapter <= from {
						highest = 0
					}
					highest = max(highest, p.Level)
				}
			}
			return l.Y(highest)
		})
	}
	switch l.Scene {
	case homeScene:
		l.behind(&t)
	case personScene:
		l.marks(&t)
	}
	return l
}

// landOfThing draws how often the chapters name something that has no level.
func (v *view) landOfThing(l *landView) {
	i := v.owner[v.Entity.ID]
	named, size := v.stretches(i)
	// Few chapters name most things, so the most of any stretch is the top.
	most := slices.Max(named)
	if most == 0 {
		return
	}
	high := func(n int) float64 { return round(landUnits - 0.9*landUnits*float64(n)/float64(most)) }
	end := func(bin int) float64 { return l.X(min(v.Upto, bin*size+1)) }
	var path strings.Builder
	path.WriteString("M" + number(l.Left) + " " + number(landUnits))
	for bin, n := range named {
		path.WriteString("V" + number(high(n)) + "H" + number(end(bin+1)))
	}
	line := chartLine{Class: "s1", Name: v.Entity.Entity.Name, ID: v.Entity.ID, Path: path.String(), Stated: true}
	line.Area = line.Path + "V" + number(landUnits) + "H" + number(l.Left) + "Z"
	l.Hero = &ridge{chartLine: line}
	l.Top = share(high(named[len(named)-1]))
	l.Word, l.Number = "In chapters", strconv.Itoa(v.Entity.Entity.Chapters)
	// The land of a thing is low, and the number needs half of it.
	l.Low = l.Top > 40
	l.fall(named, size, func(from, _ int) float64 { return high(named[(from-1)/size]) })
}

// fall lights the edge of the hero where the chapters name them. high says how
// high the edge is between two chapters.
func (l *landView) fall(named []int, size int, high func(from, to int) float64) {
	for bin, n := range named {
		if n == 0 {
			continue
		}
		from, to := bin*size+1, min(l.to, (bin+1)*size)
		x, y := l.X(from), high(from, to)
		if y >= landUnits {
			continue
		}
		// The gaps between the lights make them read as single beams.
		f := fall{X: x, Y: y, Width: round(0.6 * (l.X(min(l.to, to+1)) - x)), Height: min(landUnits-y, 520), Shade: (n*4-1)/size + 1}
		if f.Width > 0 {
			l.Falls = append(l.Falls, f)
		}
	}
}

// behind arranges the ridges behind the hero, the highest farthest away, and
// finds a place for the name of each where nobody stands in front of it.
func (l *landView) behind(t *timelineView) {
	chapters := t.To - t.From + 1
	levels := func(points []pointView) []int {
		all := make([]int, chapters)
		for i, p := range points {
			end := chapters
			if i+1 < len(points) {
				end = points[i+1].Chapter - t.From
			}
			for n := p.Chapter - t.From; n < end; n++ {
				all[n] = max(0, p.Level)
			}
		}
		return all
	}
	front := levels(t.Series[0].Points)
	type back struct {
		ridge
		levels  []int
		highest int
	}
	var all []back
	for i, s := range t.Series[1:] {
		b := back{ridge: ridge{chartLine: l.Lines[i+1]}, levels: levels(s.Points)}
		b.Path = l.path(s.Points)
		b.Area = l.area(s.Points)
		b.highest = slices.Max(b.levels)
		all = append(all, b)
	}
	slices.SortStableFunc(all, func(x, y back) int { return cmp.Compare(y.highest, x.highest) })
	for i := len(all) - 1; i >= 0; i-- {
		b := &all[i]
		b.Tone = i + 1
		best, from := 0, 0
		view := t.View - t.From + 1
		for n := range view {
			clear := float64(b.levels[n]-front[n]) >= labelRoom*float64(t.Max)
			if !clear || n > from && b.levels[n] != b.levels[from] {
				from = n
				if !clear {
					from++
					continue
				}
			}
			if wide := n - from + 1; wide > best && float64(wide) >= labelShare*float64(chapters) {
				best = wide
				b.Named, b.NameLevel = true, b.levels[n]
				b.NameX, b.NameY = share(l.X(t.From+from+wide/2)), share(l.Y(b.levels[n]))
			}
		}
		for n := range front {
			front[n] = max(front[n], b.levels[n])
		}
	}
	for _, b := range all {
		l.Backs = append(l.Backs, b.ridge)
	}
}

// marks writes a few levels beside the edge of a person.
func (l *landView) marks(t *timelineView) {
	c := t.chart(landUnits, landHigh, padding{})
	for _, s := range c.steps(t) {
		if s.X > 0.82*landUnits && s.Chapter > t.View {
			continue
		}
		l.Marks = append(l.Marks, landMark{X: share(s.X), Y: round(s.Y / landHigh * 100), TextY: round(s.TextY / landHigh * 100),
			Level: s.Level, Chapter: s.Chapter, Event: s.Event, Linked: s.Linked})
	}
}

// number picks the chapters that are written below the ground.
func (l *landView) number() {
	span := l.to - l.from
	many := roundStep(chapterSteps, func(s int) bool { return span/s <= 11 })
	few := roundStep(chapterSteps, func(s int) bool { return span/s <= 3 })
	for n := many; n < l.to; n += many {
		if x := share(l.X(n)); x <= 96 {
			l.Numbers = append(l.Numbers, landNumber{X: x, Chapter: n, Few: n%few == 0 && x <= 88})
		}
	}
	l.Numbers = append(l.Numbers, landNumber{X: 100, Chapter: l.to, Few: true})
}

// Dark is how much of the night is in the sky.
func (l *landView) Dark() float64 { return round((1-l.Day)*100) / 100 }

// Haze is how clearly the ridges behind stand out, which they do by day.
func (l *landView) Haze() float64 { return round((0.5+0.5*l.Day)*100) / 100 }

// Past reports whether the number beside the flag stands past the land, because
// the chapter shown is the last one on it.
func (l *landView) Past() bool { return l.At > 98.5 }

// Light reports whether the sun is so bright that what is written on it has to
// be dark.
func (l *landView) Light() bool { return l.Day > brightDay }
