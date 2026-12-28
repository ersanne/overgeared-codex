package companion

import (
	"cmp"
	"slices"
	"strings"
)

const (
	// shownRivals is how many others the rivals show, and fewStatements how many
	// statements make somebody one. Two are enough if characters make neither.
	shownRivals   = 16
	fewStatements = 3
	// fewRivals is the least number of them that is worth a part of the page.
	fewRivals = 2
)

// How somebody stands to the one of the page.
const (
	standsAhead  = "ahead"
	standsLevel  = "level"
	standsBehind = "behind"
	// standsUnsaid is for those of whom only characters say how they stand.
	standsUnsaid = "unsaid"
)

// rivalsView is whom the chapters measure somebody against, with who was ahead
// over the chapters. Places are shares of the width in percent.
type rivalsView struct {
	Rules  []axisLabel
	Groups []rivalGroup
	// Count is how many are shown, Ahead how many of them are ahead as stated
	// last, and Passed those who were ahead once and are behind now.
	Count, Ahead int
	Passed       []refView
	// More counts those that the chapters compare with somebody less often.
	More int
}

type rivalGroup struct {
	Stand string
	Rows  []rivalRow
}

type rivalRow struct {
	refView
	Bands  []rivalBand
	Claims []rivalMark
	Fights []rivalMark
	first  int
}

// rivalBand is a stretch of chapters in which a statement holds, until the next
// one that is not a claim.
type rivalBand struct {
	Stand    string
	X, Width float64
	// To is the chapter of the next statement, or 0 if there is none.
	From, To int
	Event    int64
}

type rivalMark struct {
	X       float64
	Chapter int
	Event   int64
	// Stand is how the other stands by a claim, and Speaker who makes it.
	Stand   string
	Speaker string
	// Won is true for a fight that the one of the page won.
	Won bool
}

// Y is where a claim stands in a row, on the side of whom it puts ahead.
func (m rivalMark) Y() int {
	switch m.Stand {
	case standsAhead:
		return 11
	case standsBehind:
		return 25
	}
	return 18
}

// standing returns how the other stands to the entity by the label of a
// comparison, or an empty string for a label that does not say.
func standing(label string, isSubject bool) string {
	switch {
	case label == "equal":
		return standsLevel
	case label == "stronger" && isSubject, label == "weaker" && !isSubject:
		return standsBehind
	case label == "stronger", label == "weaker":
		return standsAhead
	}
	return ""
}

// rivals returns whom the chapters measure somebody against, or nil if they do
// it too seldom.
func (v *view) rivals(i int, entries []entryView) *rivalsView {
	if !being(v.entities[i].Kind) || v.Upto < 2 {
		return nil
	}
	type statement struct {
		chapter int
		event   int64
		stand   string
		claim   bool
		speaker string
	}
	said := map[int][]statement{}
	var others []int
	for _, e := range v.eventsOf(i) {
		if e.Type != "comparison" || e.Doubtful() || e.Time != "now" || e.Temporary != "" {
			continue
		}
		subject, ok := v.owner[e.SubjectID]
		object, ok2 := v.owner[e.ObjectID]
		if !ok || !ok2 || subject == object {
			continue
		}
		other := object
		if other == i {
			other = subject
		}
		stand := standing(e.Label, subject == i)
		if stand == "" || !being(v.entities[other].Kind) || isNarrator(v.entities[other]) {
			continue
		}
		if said[other] == nil {
			others = append(others, other)
		}
		said[other] = append(said[other], statement{e.Chapter, e.ID, stand, e.Source == "speech", e.Speaker})
	}
	all := len(others)
	facts := func(j int) int {
		n := 0
		for _, s := range said[j] {
			if !s.claim {
				n++
			}
		}
		return n
	}
	others = slices.DeleteFunc(others, func(j int) bool { return len(said[j]) < fewStatements && facts(j) < fewStatements-1 })
	slices.SortStableFunc(others, func(x, y int) int { return cmp.Compare(len(said[y]), len(said[x])) })
	others = others[:min(len(others), shownRivals)]
	if len(others) < fewRivals {
		return nil
	}

	self := v.entities[i].Mentions[0]
	axis := v.lifeAxis()
	r := &rivalsView{Count: len(others), More: all - len(others), Rules: v.rules()}
	groups := map[string][]rivalRow{}
	for _, j := range others {
		row := rivalRow{refView: v.nameOf(j), first: said[j][0].chapter}
		// Of several statements in one chapter the last one counts.
		var firm []statement
		for _, s := range said[j] {
			if s.claim {
				row.Claims = append(row.Claims, rivalMark{X: axis.X(s.chapter), Chapter: s.chapter, Event: s.event, Stand: s.stand, Speaker: s.speaker})
				continue
			}
			if n := len(firm); n > 0 && firm[n-1].chapter == s.chapter {
				firm = firm[:n-1]
			}
			if n := len(firm); n == 0 || firm[n-1].stand != s.stand {
				firm = append(firm, s)
			}
		}
		now, once := standsUnsaid, false
		for n, s := range firm {
			band := rivalBand{Stand: s.stand, From: s.chapter, Event: s.event}
			if n+1 < len(firm) {
				band.To = firm[n+1].chapter
			}
			row.Bands = append(row.Bands, band)
			now, once = s.stand, once || s.stand == standsAhead
		}
		for n := range row.Bands {
			b := &row.Bands[n]
			end := 100.0
			if b.To > 0 {
				end = axis.X(b.To)
			}
			b.X = axis.X(b.From)
			// What the last chapter states has to be seen too.
			b.Width = max(.4, round(end-b.X))
			b.X = min(b.X, 100-b.Width)
		}
		for _, e := range entries {
			if e.Fight == nil || e.Fight.Outcome != "won" || e.Again || e.Past || e.Claim {
				continue
			}
			first, second := e.Fight.First.ID, e.Fight.Second.ID
			if first == self && second == row.ID || first == row.ID && second == self {
				row.Fights = append(row.Fights, rivalMark{X: axis.X(e.Chapter), Chapter: e.Chapter, Event: e.Event, Won: first == self})
			}
		}
		if now == standsAhead {
			r.Ahead++
		}
		if now == standsBehind && once {
			r.Passed = append(r.Passed, row.refView)
		}
		groups[now] = append(groups[now], row)
	}
	for _, stand := range []string{standsAhead, standsLevel, standsBehind, standsUnsaid} {
		if rows := groups[stand]; len(rows) > 0 {
			slices.SortStableFunc(rows, func(x, y rivalRow) int {
				return cmp.Or(cmp.Compare(x.first, y.first), strings.Compare(x.Text, y.Text))
			})
			r.Groups = append(r.Groups, rivalGroup{stand, rows})
		}
	}
	return r
}

// rules are the round chapters at which a line crosses lanes of all chapters.
func (v *view) rules() []axisLabel {
	return slices.DeleteFunc(scale(v.Upto), func(label axisLabel) bool { return label.Anchor != "middle" })
}
