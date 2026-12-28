package companion

import "slices"

const (
	// handRow is how high the row of a holder is, and handLine where in it the
	// line runs.
	handRow  = 40
	handLine = 20
)

// handsView is the way of an item from one holder to the next. Places are shares
// of the width in percent, and heights are in pixels.
type handsView struct {
	From, To int
	Height   int
	Rules    []axisLabel
	Scale    []axisLabel
	// Holders are all that the chapters name, in the order in which they do, and
	// Count how many of them the line reaches.
	Holders []refView
	Count   int
	Stays   []handStay
	Marks   []handMark
	// Now is who has it at the end of the line, with an empty Text for nobody.
	Now refView
}

// Lines returns how high the row of each holder runs.
func (h *handsView) Lines() []int {
	lines := make([]int, len(h.Holders))
	for i := range lines {
		lines[i] = i*handRow + handLine
	}
	return lines
}

// handStay is a stretch of chapters in which somebody has the item.
type handStay struct {
	refView
	X, X2    float64
	Y        int
	From, To int
	Event    int64
	// Next is the height of the row to which the line goes on, or 0 if it ends
	// or runs to the last chapter.
	Next int
}

// handMark is what a chapter says about a holder.
type handMark struct {
	refView
	X       float64
	Y       int
	Chapter int
	Event   int64
	// Change is gains, loses, has or claim.
	Change string
}

// hands follows an item through the chapters, or returns nil if the line does
// not reach two holders. Who gains it has it. A chapter that only says that
// somebody has it moves the line if nobody had it, or if the chapter after it that
// names a holder says so as well. What many can have at once, such as ore or a
// potion, has no way.
func (v *view) hands(i int) *handsView {
	if v.entities[i].Kind != "item" || slices.Contains([]string{"material", "consumable"}, v.entities[i].Sort) {
		return nil
	}
	type statement struct {
		who    int
		event  int64
		change string
	}
	said := map[int][]statement{}
	var chapters, holders []int
	lost := map[int]bool{}
	for _, e := range v.eventsOf(i) {
		object, ok := v.owner[e.ObjectID]
		who, known := v.owner[e.SubjectID]
		if !ok || !known || object != i || who == i || e.Type != "item" || e.Doubtful() || e.Time != "now" || e.Temporary != "" ||
			!slices.Contains([]string{"gains", "loses", "has"}, e.Change) || !being(v.entities[who].Kind) && v.entities[who].Kind != "faction" {
			continue
		}
		change := e.Change
		switch {
		case e.Source == "speech":
			change = "claim"
		case change == "loses" && lost[who]:
			// Many chapters look back at a loss.
			continue
		default:
			lost[who] = change == "loses"
		}
		if said[e.Chapter] == nil {
			chapters = append(chapters, e.Chapter)
		}
		if !slices.Contains(holders, who) {
			holders = append(holders, who)
		}
		said[e.Chapter] = append(said[e.Chapter], statement{who, e.ID, change})
	}
	if len(holders) < 2 {
		return nil
	}

	// has returns the last one that a chapter says has the item, or -1 if it
	// names nobody, or keep among others.
	has := func(chapter, keep int) (int, int64) {
		who, event := -1, int64(0)
		for _, s := range said[chapter] {
			if s.change != "has" {
				continue
			}
			if s.who == keep {
				return -1, 0
			}
			who, event = s.who, s.event
		}
		return who, event
	}
	type stay struct {
		who, from, to int
		event         int64
	}
	var stays []stay
	current := -1
	move := func(chapter, who int, event int64) {
		if current >= 0 {
			stays[len(stays)-1].to = chapter
		}
		if current = who; who >= 0 {
			stays = append(stays, stay{who: who, from: chapter, event: event})
		}
	}
	// again reports whether the first of the chapters that says who has the item
	// names the same one.
	again := func(chapters []int, who int) bool {
		for _, chapter := range chapters {
			if slices.ContainsFunc(said[chapter], func(s statement) bool { return s.change == "has" || s.change == "gains" }) {
				next, _ := has(chapter, current)
				return next == who
			}
		}
		return false
	}
	for n, chapter := range chapters {
		gained, event := -1, int64(0)
		over := false
		for _, s := range said[chapter] {
			switch {
			case s.change == "gains":
				gained, event = s.who, s.event
			case s.change == "loses" && s.who == gained:
				gained, over = -1, true
			case s.change == "loses" && s.who == current:
				over = true
			}
		}
		if gained >= 0 {
			if gained != current {
				move(chapter, gained, event)
			}
			continue
		}
		if over {
			move(chapter, -1, 0)
			continue
		}
		who, event := has(chapter, current)
		if who < 0 {
			continue
		}
		if current < 0 || again(chapters[n+1:], who) {
			move(chapter, who, event)
		}
	}
	// The line stops at the end of the item, or of the last one to have it.
	if current >= 0 {
		item, holder := v.fate(i), v.fate(current)
		switch {
		case item.Gone() && item.Dead >= stays[len(stays)-1].from:
			move(item.Dead, -1, 0)
		case holder.Gone() && holder.Dead >= chapters[len(chapters)-1]:
			move(holder.Dead, -1, 0)
		}
	}
	reached := map[int]bool{}
	for _, s := range stays {
		reached[s.who] = true
	}
	if len(reached) < 2 {
		return nil
	}

	first, last := chapters[0], chapters[len(chapters)-1]
	h := &handsView{From: first, To: min(v.Upto, last+max(5, (last-first)/12)), Height: len(holders) * handRow, Count: len(reached)}
	axis := &chartView{W: 100, Right: 100, from: h.From, to: h.To}
	h.Scale = axis.ends()
	for _, label := range h.Scale {
		if label.Anchor == "middle" {
			h.Rules = append(h.Rules, label)
		}
	}
	y := func(who int) int { return slices.Index(holders, who)*handRow + handLine }
	for _, who := range holders {
		h.Holders = append(h.Holders, v.nameOf(who))
	}
	for n, s := range stays {
		one := handStay{refView: v.nameOf(s.who), X: axis.X(s.from), X2: 100, Y: y(s.who), From: s.from, To: s.to, Event: s.event}
		if s.to > 0 {
			one.X2 = axis.X(s.to)
			if n+1 < len(stays) && stays[n+1].from == s.to {
				one.Next = y(stays[n+1].who)
			}
		}
		h.Stays = append(h.Stays, one)
	}
	if current >= 0 {
		h.Now = v.nameOf(current)
	}
	for _, chapter := range chapters {
		for _, s := range said[chapter] {
			h.Marks = append(h.Marks, handMark{refView: v.nameOf(s.who), X: axis.X(chapter), Y: y(s.who), Chapter: chapter, Event: s.event, Change: s.change})
		}
	}
	return h
}
