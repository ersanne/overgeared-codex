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

	"overgeared-codex/internal/fold"
	"overgeared-codex/internal/textmatch"
)

// compareView is two entities side by side. It sets what the chapters state
// next to each other and draws no conclusion from it.
type compareView struct {
	// Choices are the names to complete where no script asks for all of them,
	// the characters first.
	Choices []rowView
	// PickA and PickB are the IDs of the entities that are picked, or 0, and
	// NameA and NameB what stands in their fields.
	PickA, PickB int64
	NameA, NameB string
	// Unknown are the typed names that fit no entity, and Ambiguous those
	// that fit several.
	Unknown   []string
	Ambiguous []ambiguousName
	// Same is true if both fields name one entity.
	Same bool
	// A and B are nil unless picked.
	A, B *compareSide
	// Others are entities to set against the one that is picked alone: those
	// that events name with it if Met is true, and else the most present of
	// its kind or, for a thing, those of its sort with values in common.
	Others []rowView
	Met    bool
	// Pairs are comparisons to start from while nothing is picked.
	Pairs [][2]rowView

	// Level is nil if the two have none to show. Rows are the other attributes
	// with a stated value of either, those of both first, then the most often
	// stated, and MoreRows those beyond the first ones.
	Level          *compareRow
	Rows, MoreRows []compareRow
	// Fights is how the fights between the two ended, or nil if there were none.
	Fights *boutsBetween
	// Chart is nil if neither level has a course to draw.
	Chart *compareChart
	// Links are what each has, and HeldBy who has each, by type.
	Links  []compareLinks
	HeldBy []compareLinks
	// Between are the latest of the events in which one is the subject and the
	// other the object, the latest first, Earlier the rest of them and Events
	// the number of all.
	Between, Earlier []eventView
	Events           int
}

// boutsBetween counts the fights of two sides against each other: those that
// each won, and those that neither did.
type boutsBetween struct {
	A, B, Open int
}

type ambiguousName struct {
	Typed   string
	Field   string
	Matches []rowView
}

type compareSide struct {
	rowView
	State  fold.State
	Levels []pointView
	// Class is the class stated last, with an empty Text if none is stated.
	Class      refView
	ClassClaim bool
	// Faction is the one it belongs to most, and Role its place there.
	Faction refView
	Role    string
}

type compareRow struct {
	Attribute string
	// About is the other entity that the value concerns, with an empty Text if
	// there is none.
	About refView
	// Owner is whose version of a skill the values describe, with an empty Text
	// if there is none.
	Owner refView
	A, B  *fold.Stat
	// BarA and BarB are the lengths of the two bars in hundredths of the row,
	// both 0 unless both values are plain numbers.
	BarA, BarB float64
	// NoneA and NoneB are true in the row of the levels for a side that is of
	// a kind without levels.
	NoneA, NoneB bool
	// SeveralA and SeveralB are true in the row of the levels for a skill whose
	// owners have it at levels of their own.
	SeveralA, SeveralB bool
}

// levelled reports whether the side can have a level: it is a character or a
// monster, or a level of it is stated.
func levelled(side *compareSide) bool {
	return side.Entity.Kind == "character" || side.Entity.Kind == "monster" || side.State.Level() != nil
}

// Larger names the side with the larger of two plain numbers, or neither.
func (r compareRow) Larger() string {
	switch {
	case r.BarA > r.BarB:
		return "a"
	case r.BarB > r.BarA:
		return "b"
	}
	return ""
}

type compareLinks struct {
	Type           string
	A, B           []compareLink
	MoreA, MoreB   []compareLink
	CountA, CountB int
}

type compareLink struct {
	fold.Link
	// Both is true if the other side has it too.
	Both bool
}

// compareChart is the levels of both over the chapters up to the one shown.
type compareChart struct {
	Wide, Narrow *chartView
	// Marks are where the levels are stated, for each drawing.
	WideMarks, NarrowMarks []levelMark
}

type levelMark struct {
	Class          string
	Name           string
	X, Y           float64
	Chapter, Level int
	Event          int64
}

const (
	// shownRows, shownLinks and shownEvents bound what is listed before the
	// reader asks for the rest.
	shownRows   = 8
	shownLinks  = 8
	shownEvents = 6
	// choicesOfKind bounds the names of a kind that a field completes by itself.
	choicesOfKind = 20
	// longestBar is the length of the bar of the larger number, in hundredths
	// of the row.
	longestBar = 32.0
	// maxMarks bounds the levels that are marked on one line.
	maxMarks = 40
)

func (s *Server) compare(v *view, r *http.Request) error {
	rows := v.rows()
	c := &compareView{}
	for _, k := range byKind(rows) {
		// What has no values has nothing to compare.
		some := slices.DeleteFunc(k.Entities, func(row rowView) bool { return !being(k.Kind) && len(v.measuresOf(v.owner[row.ID])) == 0 })
		c.Choices = append(c.Choices, some[:min(len(some), choicesOfKind)]...)
	}
	v.Compare = c

	typed := false
	// pick returns the number of the entity that a field names, or -1 if it
	// names none, with what the field is to show.
	pick := func(parameter string) (int, string, error) {
		i := -1
		if value := r.FormValue(parameter); value != "" {
			id, err := strconv.ParseInt(value, 10, 64)
			if err != nil {
				return -1, "", errUnknown
			}
			n, ok := v.owner[id]
			if !ok {
				return -1, "", errUnknown
			}
			i = n
		}
		field := parameter + "n"
		if !r.Form.Has(field) {
			if i < 0 {
				return -1, "", nil
			}
			return i, rows[i].Entity.Name, nil
		}
		typed = true
		name := strings.TrimSpace(r.FormValue(field))
		if name == "" {
			return -1, "", nil
		}
		// The entity that was picked stays if the field still names it, also
		// where others share the name.
		matches := v.named(name)
		if i >= 0 && slices.Contains(matches, i) {
			return i, rows[i].Entity.Name, nil
		}
		switch len(matches) {
		case 0:
			c.Unknown = append(c.Unknown, name)
			return -1, name, nil
		case 1:
			return matches[0], rows[matches[0]].Entity.Name, nil
		}
		a := ambiguousName{Typed: name, Field: parameter}
		for _, m := range matches {
			a.Matches = append(a.Matches, rows[m])
		}
		c.Ambiguous = append(c.Ambiguous, a)
		return -1, name, nil
	}
	a, nameA, err := pick("a")
	if err != nil {
		return err
	}
	b, nameB, err := pick("b")
	if err != nil {
		return err
	}
	c.NameA, c.NameB = nameA, nameB
	if a >= 0 {
		c.PickA = rows[a].ID
	}
	if b >= 0 {
		c.PickB = rows[b].ID
	}
	if typed && len(c.Unknown) == 0 && len(c.Ambiguous) == 0 {
		query := url.Values{}
		if a >= 0 {
			query.Set("a", formatID(c.PickA))
		}
		if b >= 0 {
			query.Set("b", formatID(c.PickB))
		}
		return redirect(pageAt(v.Upto, "/compare?"+query.Encode()))
	}

	side := func(i int) *compareSide {
		if i < 0 {
			return nil
		}
		state := v.merged(v.state(i))
		side := &compareSide{rowView: rows[i], State: state, Levels: state.Levels()}
		if l, ok := latest(state.Has, "class"); ok {
			side.Class, side.ClassClaim = v.Link(l.To), l.Claim
		}
		if being(side.Entity.Kind) {
			if sides := v.sides(i); len(sides) > 0 {
				side.Faction, side.Role = v.Link(sides[0].To), v.places(i, true)[sides[0].To.Entity]
			}
		}
		return side
	}
	if a >= 0 && a == b {
		c.Same, b = true, -1
	}
	c.A, c.B = side(a), side(b)
	switch {
	case c.A == nil && c.B == nil:
		c.Pairs = pairs(rows)
	case c.A == nil:
		c.Others, c.Met = v.others(rows, b)
	case c.B == nil:
		c.Others, c.Met = v.others(rows, a)
	default:
		c.Level, c.Rows = v.compareValues(c.A, c.B)
		if len(c.Rows) > shownRows+2 {
			c.Rows, c.MoreRows = c.Rows[:shownRows], c.Rows[shownRows:]
		}
		c.Fights = v.boutsBetween(c.PickA, c.PickB)
		c.Chart = v.compareChart(c.A, c.B)
		c.Links = compareGroups(c.A.State.Has, c.B.State.Has)
		c.HeldBy = compareGroups(c.A.State.HeldBy, c.B.State.HeldBy)
		for _, e := range slices.Backward(v.eventsOf(a)) {
			subject, isSubject := v.owner[e.SubjectID]
			object, isObject := v.owner[e.ObjectID]
			if isSubject && isObject && (subject == a && object == b || subject == b && object == a) {
				c.Between = append(c.Between, v.event(e))
			}
		}
		c.Events = len(c.Between)
		if len(c.Between) > shownEvents+2 {
			c.Between, c.Earlier = c.Between[:shownEvents], c.Between[shownEvents:]
		}
	}
	return nil
}

// boutsBetween returns how the fights between two entities ended, or nil if the
// chapters tell of none. A look back at a fight that was told counts nothing.
func (v *view) boutsBetween(a, b int64) *boutsBetween {
	var n boutsBetween
	for _, e := range v.entries() {
		if e.Fight == nil || e.Again {
			continue
		}
		first, second := e.Fight.First.ID, e.Fight.Second.ID
		switch {
		case !(first == a && second == b || first == b && second == a):
		case e.Fight.Outcome != "won":
			n.Open++
		case first == a:
			n.A++
		default:
			n.B++
		}
	}
	if n == (boutsBetween{}) {
		return nil
	}
	return &n
}

// named returns the entities that have this name or alias. Where some are
// called so and others only also, the former count.
func (v *view) named(name string) []int {
	query := plain(name)
	var all, main []int
	for i, e := range v.entities {
		if slices.ContainsFunc(spellings(e), func(s string) bool { return plain(s) == query }) {
			all = append(all, i)
			if plain(e.Name) == query {
				main = append(main, i)
			}
		}
	}
	if len(main) > 0 {
		return main
	}
	return all
}

// pairs sets the most present characters against each other.
func pairs(rows []rowView) [][2]rowView {
	var leads []rowView
	for _, row := range rows {
		if row.Entity.Kind == "character" && !isNarrator(row.Entity) {
			leads = append(leads, row)
		}
		if len(leads) == 3 {
			break
		}
	}
	var all [][2]rowView
	for i := range leads {
		for j := i + 1; j < len(leads); j++ {
			all = append(all, [2]rowView{leads[i], leads[j]})
		}
	}
	return all
}

// others returns entities to set against the one with number i. For a being
// these are those that events name with it, the most often first, and true, or
// else the most present ones. For a thing they are those of its sort with
// values of the same attributes.
func (v *view) others(rows []rowView, i int) ([]rowView, bool) {
	const most = 8
	fits := func(j int) bool { return v.alike(i, j) }
	if !being(rows[i].Entity.Kind) {
		return v.measured(rows, i, most), false
	}
	times := map[int]int{}
	var met []int
	for _, e := range v.eventsOf(i) {
		subject, isSubject := v.owner[e.SubjectID]
		object, isObject := v.owner[e.ObjectID]
		if !isSubject || !isObject {
			continue
		}
		j := subject
		if j == i {
			j = object
		}
		if !fits(j) {
			continue
		}
		if times[j] == 0 {
			met = append(met, j)
		}
		times[j]++
	}
	slices.SortStableFunc(met, func(x, y int) int { return cmp.Or(cmp.Compare(times[y], times[x]), cmp.Compare(x, y)) })
	found := len(met) > 0
	if !found {
		for j := range rows {
			if fits(j) {
				met = append(met, j)
			}
		}
	}
	var all []rowView
	for _, j := range met[:min(most, len(met))] {
		all = append(all, rows[j])
	}
	return all, found
}

// measured returns up to most things of the sort of the one with number i that
// have values of the same attributes, those with the most in common first.
func (v *view) measured(rows []rowView, i, most int) []rowView {
	in := map[int]int{}
	var all []int
	for j := range rows {
		if v.alike(i, j) {
			if in[j] = v.shared(i, j); in[j] > 0 {
				all = append(all, j)
			}
		}
	}
	slices.SortStableFunc(all, func(x, y int) int { return cmp.Compare(in[y], in[x]) })
	var found []rowView
	for _, j := range all[:min(most, len(all))] {
		found = append(found, rows[j])
	}
	return found
}

var plainNumber = regexp.MustCompile(`^(\d+|\d{1,3}(,\d{3})+)(\.\d+)?%?$`)

// quantity returns the number that a stated value is, and whether it is a
// share. What a character claims is no number to measure.
func quantity(stat *fold.Stat) (n float64, share, ok bool) {
	if stat == nil || stat.Value.Claim() {
		return 0, false, false
	}
	value := strings.TrimSpace(stat.Value.Value)
	if !plainNumber.MatchString(value) {
		return 0, false, false
	}
	value, share = strings.CutSuffix(value, "%")
	n, err := strconv.ParseFloat(strings.ReplaceAll(value, ",", ""), 64)
	return n, share, err == nil
}

func (r *compareRow) measure() {
	a, shareA, okA := quantity(r.A)
	b, shareB, okB := quantity(r.B)
	if !okA || !okB || shareA != shareB || max(a, b) == 0 {
		return
	}
	length := func(n float64) float64 { return math.Round(n/max(a, b)*longestBar*100) / 100 }
	r.BarA, r.BarB = length(a), length(b)
}

// compareValues returns the row of the levels, which is nil for things that
// have no level, and the rows of the other attributes.
func (v *view) compareValues(a, b *compareSide) (*compareRow, []compareRow) {
	var level *compareRow
	levelA, levelB := a.State.Level(), b.State.Level()
	if levelled(a) || levelled(b) {
		level = &compareRow{Attribute: "level", A: levelA, B: levelB, NoneA: !levelled(a), NoneB: !levelled(b),
			SeveralA: len(a.State.AllLevels()) > 1, SeveralB: len(b.State.AllLevels()) > 1}
		level.measure()
	}
	rows := v.compareRows(without(a.State.Stats, levelA), without(b.State.Stats, levelB))
	for i := range rows {
		rows[i].measure()
	}
	return level, rows
}

// without returns pointers to all stats but one.
func without(stats []fold.Stat, one *fold.Stat) []*fold.Stat {
	var all []*fold.Stat
	for i := range stats {
		if &stats[i] != one {
			all = append(all, &stats[i])
		}
	}
	return all
}

func (v *view) compareRows(a, b []*fold.Stat) []compareRow {
	var rows []compareRow
	at := map[string]int{}
	add := func(stat *fold.Stat) *compareRow {
		link := func(r fold.Ref) (refView, string) {
			if r.Name == "" {
				return refView{}, ""
			}
			to := v.Link(r)
			if to.ID != 0 {
				return to, strconv.FormatInt(to.ID, 10)
			}
			return to, textmatch.Normalize(to.Text)
		}
		about, aboutKey := link(stat.About)
		owner, ownerKey := link(stat.Owner)
		key := textmatch.Normalize(stat.Attribute) + "\n" + aboutKey + "\n" + ownerKey
		i, ok := at[key]
		if !ok {
			i = len(rows)
			at[key] = i
			rows = append(rows, compareRow{Attribute: stat.Attribute, About: about, Owner: owner})
		}
		return &rows[i]
	}
	for i := range a {
		add(a[i]).A = a[i]
	}
	for i := range b {
		add(b[i]).B = b[i]
	}
	stated := func(r compareRow) (sides, times int) {
		for _, stat := range []*fold.Stat{r.A, r.B} {
			if stat != nil {
				sides++
				times += len(stat.History)
			}
		}
		return sides, times
	}
	slices.SortStableFunc(rows, func(x, y compareRow) int {
		xs, xt := stated(x)
		ys, yt := stated(y)
		return cmp.Or(cmp.Compare(ys, xs), cmp.Compare(yt, xt))
	})
	return rows
}

// compareChart draws the levels if both can have one and one of the two has at
// least two.
func (v *view) compareChart(a, b *compareSide) *compareChart {
	if !levelled(a) || !levelled(b) || len(a.Levels) < 2 && len(b.Levels) < 2 {
		return nil
	}
	t := &timelineView{From: 1, To: v.Upto, View: v.Upto, Max: 1, Missing: v.Missing}
	for _, side := range []*compareSide{a, b} {
		for _, p := range side.Levels {
			t.Max = max(t.Max, p.Level)
		}
		t.Series = append(t.Series, seriesView{Name: side.Entity.Name, ID: side.ID, Points: side.Levels})
	}
	marks := func(c *chartView) []levelMark {
		var all []levelMark
		for i, s := range t.Series {
			points := s.Points
			if len(points) > maxMarks {
				points = []pointView{points[0], points[len(points)-1]}
			}
			for _, p := range points {
				all = append(all, levelMark{Class: "s" + strconv.Itoa(i+1), Name: s.Name,
					X: c.X(p.Chapter), Y: c.Y(p.Level), Chapter: p.Chapter, Level: p.Level, Event: p.Event})
			}
		}
		return all
	}
	chart := &compareChart{
		Wide:   t.chart(1000, 240, padding{left: 40, top: 26, bottom: 32}),
		Narrow: t.chart(400, 220, padding{left: 28, top: 26, bottom: 28}),
	}
	chart.WideMarks, chart.NarrowMarks = marks(chart.Wide), marks(chart.Narrow)
	return chart
}

// compareGroups puts the links of the same type next to each other, those
// that both have first.
func compareGroups(a, b []fold.Group) []compareLinks {
	of := func(groups []fold.Group, kind string) []fold.Link {
		for _, g := range groups {
			if g.Type == kind {
				return g.Links
			}
		}
		return nil
	}
	key := func(r fold.Ref) string {
		if r.Entity >= 0 {
			return "#" + strconv.Itoa(r.Entity)
		}
		return textmatch.Normalize(r.Name)
	}
	marked := func(own, other []fold.Link) (first, rest []compareLink) {
		has := map[string]bool{}
		for _, l := range other {
			has[key(l.To)] = true
		}
		all := make([]compareLink, len(own))
		for i, l := range own {
			all[i] = compareLink{l, has[key(l.To)]}
		}
		slices.SortStableFunc(all, func(x, y compareLink) int {
			switch {
			case x.Both == y.Both:
				return 0
			case x.Both:
				return -1
			}
			return 1
		})
		if len(all) > shownLinks+2 {
			return all[:shownLinks], all[shownLinks:]
		}
		return all, nil
	}
	var all []compareLinks
	var types []string
	for _, g := range slices.Concat(a, b) {
		if slices.Contains(types, g.Type) {
			continue
		}
		types = append(types, g.Type)
		left, right := of(a, g.Type), of(b, g.Type)
		links := compareLinks{Type: g.Type, CountA: len(left), CountB: len(right)}
		links.A, links.MoreA = marked(left, right)
		links.B, links.MoreB = marked(right, left)
		all = append(all, links)
	}
	return all
}

// courseView is one drawing of the levels.
type courseView struct {
	Chart *chartView
	Marks []levelMark
	Class string
	View  *compareView
}

func courseOf(chart *chartView, marks []levelMark, class string, c *compareView) courseView {
	return courseView{chart, marks, class, c}
}

// holdingView is what both have of one type, or who has each of them if Held
// is true.
type holdingView struct {
	Links        compareLinks
	Held         bool
	NameA, NameB string
}

func holdingOf(links compareLinks, held bool, c *compareView) holdingView {
	return holdingView{links, held, c.A.Entity.Name, c.B.Entity.Name}
}

// Name is the heading of the links.
func (h holdingView) Name(v *view) string {
	switch {
	case h.Held && h.Links.Type == "affiliation":
		return "Tied to each"
	case h.Held:
		return v.HeldBy(h.Links.Type)
	}
	return linkNames(h.Links.Type)
}

// hasSideView is the list of one side.
type hasSideView struct {
	Class, Name string
	Count       int
	Shown, More []compareLink
}

func hasSideOf(class, name string, count int, shown, more []compareLink) hasSideView {
	return hasSideView{class, name, count, shown, more}
}
