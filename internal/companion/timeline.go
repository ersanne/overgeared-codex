package companion

import (
	"cmp"
	"context"
	"math"
	"slices"
	"strconv"
	"strings"

	"overgeared-codex/internal/fold"
	"overgeared-codex/internal/names"
)

// leads is how many characters the timeline follows if the reader names none.
const leads = 5

// timelineView is the chapters from the first to the bookmark. The reader has
// read them all, so it shows them whichever chapter the page is about.
type timelineView struct {
	From, To int
	// View is the chapter the page shows.
	View int
	// Missing are the chapters up to To without results.
	Missing []int
	// Activity[i] is the number of events of chapter From+i.
	Activity []int
	// Max is the highest level among the series, at least 1.
	Max    int
	Series []seriesView
	// Chosen is true if the reader chose whom it follows.
	Chosen bool
	// Own is true if the page is about the first of the series.
	Own bool
}

// seriesView is the levels of one character.
type seriesView struct {
	Name string
	// ID leads to the page of the entity. It is 0 if the chapter the page
	// shows does not know it yet.
	ID int64
	// Follow is the ID as of the bookmark, by which the reader chooses. It is 0
	// for somebody who is only drawn because the page is about them.
	Follow int64
	Points []pointView
}

type pointView = fold.Point

// timeline sets the timeline of the view, reading up to the bookmark. On the
// page of somebody with a level, whose ID is subject, their line leads.
func (s *Server) timeline(ctx context.Context, v *view, subject int64) error {
	all := v.known
	if v.Bookmark != v.Upto {
		var err error
		if all, err = s.known(ctx, v.Bookmark); err != nil {
			return err
		}
	}
	t := &timelineView{From: 1, To: v.Bookmark, View: v.Upto, Max: 1,
		Missing: missing(v.numbers, v.Bookmark), Activity: make([]int, v.Bookmark)}
	for _, e := range all.events {
		if e.Chapter >= t.From && e.Chapter <= t.To {
			t.Activity[e.Chapter-t.From]++
		}
	}
	add := func(i int, follow bool) {
		points := all.state(i).Levels()
		for _, p := range points {
			t.Max = max(t.Max, p.Level)
		}
		e := all.entities[i]
		one := seriesView{Name: e.Name, ID: v.idOf(e), Points: points}
		if follow {
			one.Follow = e.Mentions[0]
		}
		t.Series = append(t.Series, one)
	}
	followed, chosen := all.followed(v.Follow)
	own := -1
	if _, known := v.owner[subject]; known {
		if i, ok := all.owner[subject]; ok && being(all.entities[i].Kind) && len(all.state(i).Levels()) > 0 {
			own, t.Own = i, true
			add(i, slices.Contains(followed, i))
		}
	}
	for _, i := range followed {
		if i != own {
			add(i, true)
		}
	}
	t.Chosen = chosen
	v.Timeline = t
	return nil
}

// idOf returns the ID under which the view knows an entity of a later
// chapter, or 0. Where the view still keeps its names apart, the one with the
// same name counts, and otherwise the most mentioned one.
func (v *view) idOf(later names.Entity) int64 {
	found := -1
	for _, mention := range later.Mentions {
		i, ok := v.owner[mention]
		if !ok {
			continue
		}
		if names.Of(v.entities[i].Name, later.Kind) == names.Of(later.Name, later.Kind) {
			return v.entities[i].Mentions[0]
		}
		if found < 0 || i < found {
			found = i
		}
	}
	if found < 0 {
		return 0
	}
	return v.entities[found].Mentions[0]
}

// isNarrator reports whether the entity is a narrator that nobody has named.
func isNarrator(e names.Entity) bool { return names.Of(e.Name, e.Kind) == names.Narrator }

// chartView is the geometry of one drawing of a timeline, in units of its
// viewBox. Chapter From is at Left and the bookmark at Right, the edge of the
// drawing, so that nothing later has a place in it.
type chartView struct {
	W, H                     float64
	Left, Right, Top, Bottom float64
	from, to, max            int

	Grid []gridLine
	// Ticks is the path of the marks below the baseline.
	Ticks  string
	Labels []axisLabel
	// Lines are the series, the lead first.
	Lines []chartLine
	// Steps are the levels of the lead that are written beside its line.
	Steps []stepLabel
	// Gaps are the runs of chapters without results.
	Gaps []gap
	// Cursor is where the chapter of the page is.
	Cursor float64
}

type gridLine struct {
	Level int
	Y     float64
}

type axisLabel struct {
	X       float64
	Chapter int
	// Anchor is the text-anchor of a number that ends numbers.
	Anchor string
}

type chartLine struct {
	// Class is s1 to s5, or s6 for the last of five who are followed on the
	// page of somebody else.
	Class string
	Name  string
	ID    int64
	// Path is the step line, Lost the steps of it below the highest level so
	// far, and Area the shape between the line and the baseline.
	Path, Lost string
	Area       string
	// Level is the one in force at the chapter of the page, and Stated is
	// false if none was stated by then. DotY is how high it is.
	Level  int
	Stated bool
	DotY   float64
	// LabelY is where the level at the end of the line is written.
	LabelY float64
}

// gutterRunes is the longest name that the map writes.
const gutterRunes = 18

// shortened is a name cut to at most n letters.
func shortened(name string, n int) string {
	if r := []rune(name); len(r) > n {
		return strings.TrimSpace(string(r[:n-1])) + "…"
	}
	return name
}

// levelAt returns the level in force at a chapter, and false before the first
// stated one.
func levelAt(points []pointView, chapter int) (level int, stated bool) {
	for _, p := range points {
		if p.Chapter > chapter {
			break
		}
		level, stated = p.Level, true
	}
	return level, stated
}

type stepLabel struct {
	X, Y, TextY float64
	Level       int
	Chapter     int
	Event       int64
	// Linked is true if the page shows a chapter that holds the event.
	Linked bool
}

type gap struct{ X, Width float64 }

type padding struct{ left, right, top, bottom float64 }

const (
	// labelSpace is the least distance between two chapter numbers.
	labelSpace = 60
	// maxSteps bounds the levels written beside the lead line.
	maxSteps = 4
)

// ends numbers the first chapter, the bookmark and round chapters between
// them, few enough for a phone.
func (c *chartView) ends() []axisLabel {
	labels := []axisLabel{{X: c.X(c.from), Chapter: c.from, Anchor: "start"}}
	if c.to <= c.from {
		return labels
	}
	span := c.to - c.from
	step := roundStep(chapterSteps, func(s int) bool { return span/s <= 5 })
	for n := step; n < c.to; n += step {
		if share := float64(n-c.from) / float64(span); share >= 0.1 && share <= 0.86 {
			labels = append(labels, axisLabel{X: c.X(n), Chapter: n, Anchor: "middle"})
		}
	}
	return append(labels, axisLabel{X: c.X(c.to), Chapter: c.to, Anchor: "end"})
}

// Tie is where the line from the end of a series to its name ends.
func (c *chartView) Tie() float64 { return c.Right + 11 }

func round(v float64) float64 { return math.Round(v*10) / 10 }

func number(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// X returns where a chapter is.
func (c *chartView) X(chapter int) float64 {
	if c.to <= c.from {
		return c.Right
	}
	return round(c.Left + float64(chapter-c.from)/float64(c.to-c.from)*(c.Right-c.Left))
}

// Y returns how high a level is. One below zero is drawn on the baseline.
func (c *chartView) Y(level int) float64 {
	return round(c.Bottom - float64(max(level, 0))/float64(c.max)*(c.Bottom-c.Top))
}

// Percent returns a horizontal position as a share of the width.
func (c *chartView) Percent(x float64) string { return number(math.Round(x/c.W*10000)/100) + "%" }

// path returns the steps of a series: a level holds until the chapter that
// states the next one, and the last one up to the bookmark.
func (c *chartView) path(points []pointView) string { return c.steppath(points, true) }

// parted returns the same line in two parts. The steps that stay below the
// highest level so far, down and up again, are in the second, so that a level
// that is lost for a while does not outweigh what was gained.
func (c *chartView) parted(points []pointView) (line, lost string) {
	highest := math.MinInt
	var b strings.Builder
	for i, p := range points {
		if i > 0 && max(p.Level, points[i-1].Level) <= highest && p.Level != points[i-1].Level {
			b.WriteString("M" + number(c.X(p.Chapter)) + " " + number(c.Y(points[i-1].Level)) + "V" + number(c.Y(p.Level)))
		}
		highest = max(highest, p.Level)
	}
	return c.steppath(points, false), b.String()
}

// steppath writes the steps of a series, all of them or without those below
// the highest level so far.
func (c *chartView) steppath(points []pointView, all bool) string {
	if len(points) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("M" + number(c.X(points[0].Chapter)) + " " + number(c.Y(points[0].Level)))
	highest := points[0].Level
	for i, p := range points[1:] {
		b.WriteString("H" + number(c.X(p.Chapter)))
		if all || max(p.Level, points[i].Level) > highest || p.Level == points[i].Level {
			b.WriteString("V" + number(c.Y(p.Level)))
		} else {
			b.WriteString("M" + number(c.X(p.Chapter)) + " " + number(c.Y(p.Level)))
		}
		highest = max(highest, p.Level)
	}
	b.WriteString("H" + number(c.Right))
	return b.String()
}

// area returns the shape between the steps of a series and the baseline.
func (c *chartView) area(points []pointView) string {
	if len(points) == 0 {
		return ""
	}
	return c.path(points) + "V" + number(c.Bottom) + "H" + number(c.X(points[0].Chapter)) + "Z"
}

// roundStep returns the first of 1, 5, 10, 25 or 50, 100, 250, 500 and their
// thousandfold that is wide enough.
func roundStep(steps []int, wide func(int) bool) int {
	for scale := 1; ; scale *= 1000 {
		for _, s := range steps {
			if wide(s * scale) {
				return s * scale
			}
		}
	}
}

var (
	chapterSteps = []int{1, 5, 10, 50, 100, 250, 500}
	levelSteps   = []int{1, 5, 10, 25, 50, 100, 250, 500}
)

// levelStep is the distance of the level lines, of which there are at most
// four.
func levelStep(highest int) int {
	return roundStep(levelSteps, func(s int) bool { return highest/s <= 4 })
}

func (t *timelineView) chart(w, h float64, p padding) *chartView {
	c := &chartView{W: w, H: h, Left: p.left, Right: w - p.right, Top: p.top, Bottom: h - p.bottom,
		from: t.From, to: t.To, max: max(1, t.Max)}

	if len(t.Series) > 0 {
		step := levelStep(c.max)
		for level := step; level <= c.max; level += step {
			y := c.Y(level)
			c.Grid = append(c.Grid, gridLine{Level: level, Y: y})
		}
	}

	unit := 0.0
	if t.To > t.From {
		unit = (c.Right - c.Left) / float64(t.To-t.From)
	}
	major := roundStep(chapterSteps, func(s int) bool { return unit == 0 || float64(s)*unit >= labelSpace })
	minor := roundStep(chapterSteps, func(s int) bool { return unit == 0 || float64(s)*unit >= 14 })
	var ticks strings.Builder
	for n := (t.From + minor - 1) / minor * minor; n <= t.To; n += minor {
		length := "4"
		if n%major == 0 {
			length = "8"
		}
		ticks.WriteString("M" + number(c.X(n)) + " " + number(c.Bottom) + "v" + length)
	}
	c.Ticks = ticks.String()
	for n := (t.From + major - 1) / major * major; n <= t.To; n += major {
		// A number at an edge would stick out of the frame.
		if x := c.X(n); x >= c.Left+12 && x <= c.Right-16 {
			c.Labels = append(c.Labels, axisLabel{X: x, Chapter: n})
		}
	}

	for i, s := range t.Series {
		if len(s.Points) == 0 {
			continue
		}
		level, stated := levelAt(s.Points, t.View)
		line := chartLine{Class: "s" + strconv.Itoa(i+1), Name: s.Name, ID: s.ID,
			Level: level, Stated: stated,
			DotY: c.Y(level), LabelY: min(max(c.Y(s.Points[len(s.Points)-1].Level)-9, 18), c.Bottom-8)}
		line.Path, line.Lost = c.parted(s.Points)
		if i == 0 {
			line.Area = c.area(s.Points)
		}
		c.Lines = append(c.Lines, line)
	}

	for i := 0; i < len(t.Missing); i++ {
		first := t.Missing[i]
		last := first
		for i+1 < len(t.Missing) && t.Missing[i+1] == last+1 {
			i++
			last++
		}
		width := max(2, round(float64(last-first+1)*unit))
		c.Gaps = append(c.Gaps, gap{X: max(c.Left, min(round(c.X(first)-unit/2), c.Right-width)), Width: width})
	}

	c.Cursor = c.X(t.View)
	return c
}

// steps picks the levels of the lead that are written beside its line: those
// that first pass a level line or half of the distance to one, well apart from
// each other and from the edges.
func (c *chartView) steps(t *timelineView) []stepLabel {
	if len(t.Series) == 0 {
		return nil
	}
	points := t.Series[0].Points
	width := c.Right - c.Left
	unit := max(1, levelStep(c.max)/2)
	var passing []pointView
	for i := 1; i < len(points); i++ {
		x := c.X(points[i].Chapter)
		if points[i].Level/unit > points[i-1].Level/unit && x >= c.Left+0.08*width && x <= c.Right-0.12*width {
			passing = append(passing, points[i])
		}
	}
	// Take the passing level nearest to each of a few evenly spread places.
	var picked []pointView
	for n := 1; n <= maxSteps; n++ {
		place := c.Left + float64(n)/(maxSteps+1)*width
		var best *pointView
		for i, p := range passing {
			x := c.X(p.Chapter)
			apart := !slices.ContainsFunc(picked, func(q pointView) bool { return math.Abs(c.X(q.Chapter)-x) < 0.15*width })
			if apart && (best == nil || math.Abs(x-place) < math.Abs(c.X(best.Chapter)-place)) {
				best = &passing[i]
			}
		}
		if best != nil {
			picked = append(picked, *best)
		}
	}
	slices.SortFunc(picked, func(x, y pointView) int { return cmp.Compare(x.Chapter, y.Chapter) })
	var labels []stepLabel
	for _, p := range picked {
		y := c.Y(p.Level)
		text := c.clear(t, c.X(p.Chapter)+7, y)
		if text < 0 {
			continue
		}
		labels = append(labels, stepLabel{X: c.X(p.Chapter), Y: y, TextY: text, Level: p.Level,
			Chapter: p.Chapter, Event: p.Event, Linked: p.Chapter <= t.View})
	}
	return labels
}

// stepWidth is about how wide a level with its chapter is beside the line.
const stepWidth = 88

// clear returns the height for the text of a level at y that starts at x. Of
// the places below and above the line it is the first that no line runs through,
// or -1 if there is none.
func (c *chartView) clear(t *timelineView, x, y float64) float64 {
	for _, off := range []float64{22, 40, -10, 58} {
		text := y + off
		if text > c.Bottom-6 || text-12 < 0 {
			continue
		}
		crossed := slices.ContainsFunc(t.Series, func(s seriesView) bool {
			for i, p := range s.Points {
				if i > 0 && c.X(p.Chapter) > x && c.X(p.Chapter) < x+stepWidth {
					before := c.Y(s.Points[i-1].Level)
					if low, high := max(before, c.Y(p.Level)), min(before, c.Y(p.Level)); low > text-12 && high < text {
						return true
					}
				}
				from, to, at := c.X(p.Chapter), c.Right, c.Y(p.Level)
				if i+1 < len(s.Points) {
					to = c.X(s.Points[i+1].Chapter)
				}
				if from < x+stepWidth && to > x && at > text-14 && at < text+4 {
					return true
				}
			}
			return false
		})
		if !crossed {
			return text
		}
	}
	return -1
}
