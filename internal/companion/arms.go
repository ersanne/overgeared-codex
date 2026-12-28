package companion

import (
	"cmp"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"overgeared-codex/internal/fold"
)

// fewArms is the least number of weapons that make a chart.
const fewArms = 3

// powers are the attributes that say how strong a weapon is, the usual one
// first.
var powers = []string{"attack power", "physical attack power", "magic attack power"}

// armsView is the attack power of the weapons over the chapters, for a desktop,
// a tablet and a phone.
type armsView struct {
	Count  int
	Charts []armsChart
}

type armsChart struct {
	Class                          string
	W, H, Left, Right, Top, Bottom float64
	Grid                           []gridLine
	Labels                         []axisLabel
	// Best is the line of the strongest one stated so far.
	Best string
	Arms []armMark
}

type armMark struct {
	itemView
	Power, Chapter int
	// Record is true if none was stronger when a chapter first stated it.
	Record  bool
	X, Y, R float64
	Short   string
	// Named is true if the name has room, which is at TextX and TextY.
	Named        bool
	TextX, TextY float64
	Anchor       string
}

// Said is the power as the axis writes it.
func (a armMark) Said() string { return fold.Thousands(a.Power) }

var firstNumber = regexp.MustCompile(`\d[\d,]*`)

// powerOf returns the first attack power that the chapters state for an item as
// a fact, and the chapter that does. Of a range it is the lower end.
func powerOf(s fold.State) (power, chapter int) {
	for _, attribute := range powers {
		for _, stat := range s.Stats {
			if plain(stat.Attribute) != attribute || stat.About.Name != "" || stat.Owner.Name != "" {
				continue
			}
			for _, said := range stat.History {
				if said.Change || said.Effect || said.Claim() || strings.Contains(said.Value, "%") {
					continue
				}
				if n, err := strconv.Atoi(strings.ReplaceAll(firstNumber.FindString(said.Value), ",", "")); err == nil && n > 0 {
					return n, said.Chapter
				}
			}
		}
	}
	return 0, 0
}

// arms draws those of the items that have an attack power, or returns nil if
// they are too few.
func (v *view) arms(items []itemView) *armsView {
	var all []armMark
	for _, item := range items {
		if power, chapter := powerOf(v.state(v.owner[item.ID])); power > 0 {
			all = append(all, armMark{itemView: item, Power: power, Chapter: chapter})
		}
	}
	if len(all) < fewArms {
		return nil
	}
	slices.SortStableFunc(all, func(x, y armMark) int {
		return cmp.Or(cmp.Compare(x.Chapter, y.Chapter), cmp.Compare(y.Power, x.Power))
	})
	best := 0
	for i := range all {
		if all[i].Power > best {
			best, all[i].Record = all[i].Power, true
		}
	}
	a := &armsView{Count: len(all)}
	for _, size := range []struct {
		class     string
		w, h      float64
		left      float64
		edge      float64
		everybody bool
	}{{"arms-wide", 1240, 500, 58, 40, true}, {"arms-middle", 760, 480, 54, 30, true}, {"arms-narrow", 380, 340, 46, 14, false}} {
		c := armsChart{Class: size.class, W: size.w, H: size.h, Left: size.left, Right: size.w - size.edge, Top: 26, Bottom: size.h - 28}
		c.draw(all, v.Upto, size.everybody)
		a.Charts = append(a.Charts, c)
	}
	return a
}

// draw places the weapons, which are in the order of the chapters. The powers
// span several orders of magnitude, so equal steps up are equal factors.
func (c *armsChart) draw(all []armMark, upto int, everybody bool) {
	axis := &chartView{W: c.W, Left: c.Left, Right: c.Right, from: 1, to: upto}
	low, high := all[0].Power, all[0].Power
	for _, a := range all {
		low, high = min(low, a.Power), max(high, a.Power)
	}
	bottom, top := math.Log(float64(low)*0.8), math.Log(float64(high)*1.15)
	y := func(power int) float64 {
		return round(c.Bottom - (math.Log(float64(power))-bottom)/(top-bottom)*(c.Bottom-c.Top))
	}
	last := c.H
	for tens := 1; tens <= high; tens *= 10 {
		for _, n := range []int{tens, 2 * tens, 5 * tens} {
			if at := y(n); at <= c.Bottom && at >= c.Top && last-at >= 26 {
				c.Grid = append(c.Grid, gridLine{Level: n, Y: at})
				last = at
			}
		}
	}
	major := roundStep(chapterSteps, func(s int) bool { return upto <= 1 || float64(s)/float64(upto-1)*(c.Right-c.Left) >= labelSpace })
	for n := major; n <= upto; n += major {
		if x := axis.X(n); x <= c.Right-16 {
			c.Labels = append(c.Labels, axisLabel{X: x, Chapter: n})
		}
	}

	c.Arms = slices.Clone(all)
	var line strings.Builder
	var taken []box
	for i := range c.Arms {
		a := &c.Arms[i]
		a.X, a.Y, a.R = axis.X(a.Chapter), y(a.Power), 4.5
		if a.Record {
			a.R = 6.5
			if line.Len() == 0 {
				line.WriteString("M" + number(a.X) + " " + number(a.Y))
			} else {
				line.WriteString("H" + number(a.X) + "V" + number(a.Y))
			}
		}
		taken = append(taken, box{a.X - a.R, a.Y - a.R, a.X + a.R, a.Y + a.R})
	}
	c.Best = line.String() + "H" + number(c.Right)
	// A name does not stand on the line of the strongest.
	var on []box
	x0, y0 := c.Right, 0.0
	for _, a := range slices.Backward(c.Arms) {
		if a.Record {
			if y0 > 0 {
				on = append(on, box{x0 - 2, y0, x0 + 2, a.Y})
			}
			on = append(on, box{a.X, a.Y - 2, x0, a.Y + 2})
			x0, y0 = a.X, a.Y
		}
	}

	// The strongest of their time are named first, then the highest ratings.
	order := make([]*armMark, len(c.Arms))
	for i := range c.Arms {
		order[i] = &c.Arms[i]
	}
	weight := func(a *armMark) int {
		if a.Record {
			return 1 << 20
		}
		return a.rank*50 + a.Entity.Chapters
	}
	slices.SortStableFunc(order, func(x, y *armMark) int { return cmp.Compare(weight(y), weight(x)) })
	for _, a := range order {
		if !a.Record && !everybody {
			continue
		}
		a.Short = shortened(a.Entity.Name, 26)
		letter := 7.2
		if a.Record {
			letter = 8.2
		}
		width := float64(len([]rune(a.Short)))*letter + 2
		gap := a.R + 5
		for _, place := range []struct {
			dx, dy float64
			anchor string
		}{{gap, 5, "start"}, {-gap, 5, "end"}, {0, -gap - 1, "middle"}, {0, gap + 11, "middle"},
			{a.R, -a.R - 3, "start"}, {-a.R, -a.R - 3, "end"}, {a.R, a.R + 14, "start"}, {-a.R, a.R + 14, "end"}} {
			b := box{left: a.X + place.dx, top: a.Y + place.dy - 12, bottom: a.Y + place.dy + 4}
			switch place.anchor {
			case "end":
				b.left -= width
			case "middle":
				b.left -= width / 2
			}
			b.right = b.left + width
			if b.left < c.Left || b.right > c.W || b.top < 0 || b.bottom > c.Bottom || !b.free(taken) || !b.free(on) {
				continue
			}
			taken = append(taken, b)
			a.Named, a.TextX, a.TextY, a.Anchor = true, round(a.X+place.dx), round(a.Y+place.dy), place.anchor
			break
		}
	}
}
