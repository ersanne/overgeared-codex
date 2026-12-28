package companion

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"overgeared-codex/internal/fold"
)

// shownLines is how many effects and values an item window lists before the
// fold with the others.
const shownLines = 5

// itemWindow is the values of an item in the order in which a window of the
// game gives them.
type itemWindow struct {
	// Plus is the enhancement, such as "+8", or nil if none is stated or it is
	// zero.
	Plus *fold.Stat
	// Main is what the item is judged by, its attack power or its defense, or
	// nil.
	Main *fold.Stat
	Wear *wearView
	// Lines are the effects and then the values without a place of their own.
	Lines    []fold.Stat
	Requires []fold.Stat
	Skills   []fold.Link
}

// wearView is a durability that is stated as what is left of a whole.
type wearView struct {
	fold.Stat
	Left, Whole string
	// Share is how much is left, in percent.
	Share float64
}

var (
	enhanced   = regexp.MustCompile(`^\+[1-9]\d*$`)
	durability = regexp.MustCompile(`^([\d,]+) ?/ ?([\d,]+)$`)
	// mains are the attributes that can be the main one, the first one first.
	mains = []string{"attack power", "physical attack power", "magic attack power", "defense"}
)

// mainLength is how long a value can be to stand in large numbers.
const mainLength = 14

func wearOf(stat fold.Stat) *wearView {
	m := durability.FindStringSubmatch(strings.TrimSpace(stat.Value.Value))
	if m == nil {
		return nil
	}
	left, _ := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", ""), 64)
	whole, _ := strconv.ParseFloat(strings.ReplaceAll(m[2], ",", ""), 64)
	if whole == 0 {
		return nil
	}
	return &wearView{Stat: stat, Left: m[1], Whole: m[2], Share: min(100, 100*left/whole)}
}

// ItemWindow sorts the values of an item into its window. Every value of the
// sheet but the rating is in it once.
func (e *entityView) ItemWindow() itemWindow {
	var w itemWindow
	main := func(stat fold.Stat) int {
		if stat.About.Name != "" || stat.Value.Effect || len([]rune(stat.Value.Value)) > mainLength {
			return -1
		}
		return slices.Index(mains, plain(stat.Attribute))
	}
	best := -1
	for i, stat := range e.Sheet.Rest {
		if at := main(stat); at >= 0 && (best < 0 || at < main(e.Sheet.Rest[best])) {
			best = i
		}
	}
	var others []fold.Stat
	for i, stat := range e.Sheet.Rest {
		name, own := plain(stat.Attribute), stat.About.Name == ""
		switch {
		case i == best:
			w.Main = &stat
			continue
		case own && w.Plus == nil && name == "enhancement" && enhanced.MatchString(strings.TrimSpace(stat.Value.Value)):
			w.Plus = &stat
			continue
		case own && w.Wear == nil && name == "durability":
			if w.Wear = wearOf(stat); w.Wear != nil {
				continue
			}
		case own && strings.HasPrefix(name, "required "):
			w.Requires = append(w.Requires, stat)
			continue
		}
		if stat.Value.Effect {
			w.Lines = append(w.Lines, stat)
		} else {
			others = append(others, stat)
		}
	}
	w.Lines = append(w.Lines, others...)
	for _, g := range e.State.Has {
		if g.Type == "skill" {
			w.Skills = append(w.Skills, g.Links...)
		}
	}
	return w
}

// Needs is what a requirement asks for, without the word that all of them have.
func (itemWindow) Needs(stat fold.Stat) string {
	return strings.TrimSpace(stat.Attribute[min(len(stat.Attribute), len("required ")):])
}
