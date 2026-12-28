package companion

import (
	"cmp"
	"math"
	"slices"
)

const (
	// realmHouses is how many factions the map shows, and realmFew the least
	// people that one of them has.
	realmHouses = 14
	realmFew    = 3
	// realmPeople is how many people it shows, those in most chapters first.
	realmPeople = 80
	// realmSides is how many factions one of them is tied to on the map.
	realmSides = 3
	realmWide  = 1440.0
	realmHigh  = 600.0
	// realmSteps is how often the places are improved.
	realmSteps = 400
)

// realmView is a map of the greatest factions with their people. Whoever is in
// several factions stands between them.
type realmView struct {
	W, H float64
	// Nodes are the factions and then their people. A line names its ends by
	// their numbers, by which realm.js finds them too.
	Nodes []realmNode
	// Bonds are the alliances and enmities, and Ties what binds the people.
	Bonds, Ties []realmLine
	// Left is how many people the map leaves out.
	Left int
	// Small is true for the drawing on the home page, which names the factions
	// that have the room and leads to the map.
	Small bool
}

type realmNode struct {
	// NameY is where the name of a faction stands below its mark.
	NameY float64
	refView
	House   bool
	X, Y, R float64
	// People is how many a faction has, and Chapters in how many a person is.
	People, Chapters int
	// Shared is true for a person with several factions on the map.
	Shared bool
	Short  string
	// TextX, TextY and Anchor place the name of a person beside the mark.
	TextX, TextY float64
	Anchor       string
	// Quiet is true for a name that has no room. It shows for the person that
	// is pointed at.
	Quiet bool
}

// Ground is how far the colour of a faction reaches around its mark.
func (n realmNode) Ground() float64 { return round(1.9*n.R + 60) }

// Across is the width of the mark.
func (n realmNode) Across() float64 { return 2 * n.R }

// Beside is where the number of the people stands, right of the mark's middle
// and below it.
func (n realmNode) Beside() float64 { return round(n.R * .74) }

type realmLine struct {
	A, B int
	// Class is ally, foe or in.
	Class string
	Path  string
}

// realm returns the map, or nil for fewer than two factions with people. A
// faction that is no more has no place on it.
func (v *view) realm(small bool) *realmView {
	m := &realmView{W: realmWide, H: realmHigh, Small: small}
	at := map[int]int{} // the node of an entity
	var houses []factionView
	for i, e := range v.entities {
		if e.Kind != "faction" || len(houses) == realmHouses {
			continue
		}
		f := v.faction(i)
		if f.Members < realmFew || f.Fate.Gone() {
			continue
		}
		at[i] = len(houses)
		houses = append(houses, f)
		m.Nodes = append(m.Nodes, realmNode{refView: refView{Text: e.Name, ID: f.ID}, House: true, People: f.Members,
			R: round(min(74, 24+6*math.Sqrt(float64(f.Members))))})
	}
	if len(houses) < 2 {
		return nil
	}
	m.bind(houses)
	most := 1
	for i, e := range v.entities {
		if e.Kind != "character" || isNarrator(e) {
			continue
		}
		var sides []int
		for _, l := range v.sides(i) {
			if house, ok := at[l.To.Entity]; ok && len(sides) < realmSides && !slices.Contains(sides, house) {
				sides = append(sides, house)
			}
		}
		if len(sides) == 0 {
			continue
		}
		if len(m.Nodes) == len(houses)+realmPeople {
			m.Left++
			continue
		}
		most = max(most, e.Chapters)
		node := len(m.Nodes)
		m.Nodes = append(m.Nodes, realmNode{refView: refView{Text: e.Name, ID: e.Mentions[0]}, Chapters: e.Chapters, Shared: len(sides) > 1,
			R: round(3.5 + 8.5*math.Sqrt(float64(e.Chapters)/float64(most))), Short: shortened(e.Name, gutterRunes)})
		for _, house := range sides {
			m.Ties = append(m.Ties, realmLine{A: house, B: node, Class: "in"})
		}
	}
	m.settle()
	m.name()
	for i, l := range m.Ties {
		a, b := m.Nodes[l.A], m.Nodes[l.B]
		m.Ties[i].Path = "M" + number(a.X) + " " + number(a.Y) + "L" + number(b.X) + " " + number(b.Y)
	}
	for i, l := range m.Bonds {
		a, b := m.Nodes[l.A], m.Nodes[l.B]
		// The line is bent, so that it does not hide behind a straight one.
		m.Bonds[i].Path = "M" + number(a.X) + " " + number(a.Y) + "Q" + number(round((a.X+b.X)/2+(b.Y-a.Y)*bend)) + " " +
			number(round((a.Y+b.Y)/2-(b.X-a.X)*bend)) + " " + number(b.X) + " " + number(b.Y)
	}
	return m
}

// bend is how far the middle of a line between two factions is off the straight
// one, as a share of its length.
const bend = 0.12

// bind draws the lines between the factions. A pair that the chapters call
// both allies and enemies has a line for each, bent to different sides.
func (m *realmView) bind(houses []factionView) {
	node := map[int64]int{}
	for i, f := range houses {
		node[f.ID] = i
	}
	for i, f := range houses {
		for _, sort := range []struct {
			class string
			refs  []refView
		}{{"ally", f.Allies}, {"foe", f.Enemies}} {
			for _, ref := range sort.refs {
				other, ok := node[ref.ID]
				if !ok || other == i {
					continue
				}
				l := realmLine{A: min(i, other), B: max(i, other), Class: sort.class}
				if sort.class == "foe" {
					l.A, l.B = l.B, l.A
				}
				if !slices.Contains(m.Bonds, l) {
					m.Bonds = append(m.Bonds, l)
				}
			}
		}
	}
}

// settle finds a place for every node: all push each other away, and a person
// is drawn to their factions. The start is the same every time, and so is the
// result. realm.js moves people by the same forces, so that they stay where
// they are until a faction moves.
func (m *realmView) settle() {
	n := len(m.Nodes)
	houses := 0
	for i := range m.Nodes {
		if m.Nodes[i].House {
			houses++
		}
	}
	for i := range m.Nodes {
		// A spiral of even density.
		k, spread := float64(i), 1.0
		if m.Nodes[i].House {
			spread = 0.44 * math.Sqrt((k+0.3)/float64(houses))
		} else {
			spread = 0.4 * math.Sqrt(float64(i-houses+1)/float64(n-houses))
		}
		angle := k * 2.399963
		m.Nodes[i].X, m.Nodes[i].Y = m.W*(0.5+spread*math.Cos(angle)), m.H*(0.5+spread*math.Sin(angle))
	}
	dx, dy := make([]float64, n), make([]float64, n)
	for step := range realmSteps {
		clear(dx)
		clear(dy)
		for i := range n {
			for j := i + 1; j < n; j++ {
				a, b := &m.Nodes[i], &m.Nodes[j]
				// Names are wider than high, so the drawing needs more room to the
				// sides.
				ex, ey := (a.X-b.X)*0.75, a.Y-b.Y
				d := math.Hypot(ex, ey) + 0.01
				push := 900.0
				switch {
				case a.House && b.House:
					push = 90000
				case a.House || b.House:
					push = 3500
				}
				f := push / (d * d)
				if gap := a.R + b.R + 13 - d; gap > 0 {
					f += gap / 2
				}
				dx[i] += ex / d * f
				dy[i] += ey / d * f
				dx[j] -= ex / d * f
				dy[j] -= ey / d * f
			}
		}
		for _, l := range m.Ties {
			a, b := m.Nodes[l.A], m.Nodes[l.B]
			ex, ey := b.X-a.X, b.Y-a.Y
			d := math.Hypot(ex, ey) + 0.01
			f := (d - a.R - 34) * 0.12
			dx[l.A] += ex / d * f / 4
			dy[l.A] += ey / d * f / 4
			dx[l.B] -= ex / d * f
			dy[l.B] -= ey / d * f
		}
		// In the last steps the factions stay where they are, and the people
		// leave the names below them.
		held := step >= realmSteps*2/3
		for _, h := range m.Nodes {
			if !h.House || !held {
				continue
			}
			for j, p := range m.Nodes {
				if low := h.Y + h.R + 26 + p.R; !p.House && p.Y > h.Y && p.Y < low && math.Abs(p.X-h.X) < float64(len([]rune(h.Text)))*5.6+p.R {
					dy[j] += (low - p.Y) / 2
				}
			}
		}
		// The steps get smaller, so that the drawing comes to rest.
		heat := 14*(1-float64(step)/realmSteps) + 0.3
		for i := range m.Nodes {
			node := &m.Nodes[i]
			if node.House && held {
				continue
			}
			dx[i] += (m.W/2 - node.X) * 0.002
			dy[i] += (m.H/2 - node.Y) * 0.005
			length := math.Hypot(dx[i], dy[i]) + 0.01
			move := min(length, heat) / length
			node.X, node.Y = m.within(*node, node.X+dx[i]*move, node.Y+dy[i]*move)
		}
	}
	for i := range m.Nodes {
		m.Nodes[i].X, m.Nodes[i].Y = round(m.Nodes[i].X), round(m.Nodes[i].Y)
	}
}

// within keeps a node inside the drawing, a faction with its name.
func (m *realmView) within(n realmNode, x, y float64) (float64, float64) {
	side, top, below := 20.0, 14.0, 0.0
	if n.House {
		side, top, below = 100, n.R+4, 22
	}
	return min(max(x, side), m.W-side), min(max(y, top), m.H-top-below)
}

// box is the room that a mark or a text takes.
type box struct{ left, top, right, bottom float64 }

func (b box) meets(o box) bool {
	return b.left < o.right && o.left < b.right && b.top < o.bottom && o.top < b.bottom
}

func (b box) free(taken []box) bool { return !slices.ContainsFunc(taken, b.meets) }

// name writes the names of people beside their marks as far as they have room,
// those in most chapters first. On the small drawing it is the names of the
// factions that need room, and nobody else has one.
func (m *realmView) name() {
	var taken []box
	order := make([]int, len(m.Nodes))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(i, j int) int { return cmp.Compare(m.Nodes[j].People, m.Nodes[i].People) })
	for _, i := range order {
		n := &m.Nodes[i]
		if !n.House {
			continue
		}
		letter := 5.6 // half of its width
		if m.Small {
			letter = 14
		}
		n.NameY = n.R + 6 + 2*letter
		half := float64(len([]rune(n.Text)))*letter + 4
		b := box{n.X - half, n.Y + n.R + 2, n.X + half, n.Y + n.R + 6 + 3*letter}
		if m.Small {
			n.Quiet = !b.free(taken) || b.left < 0 || b.right > m.W
		}
		taken = append(taken, box{n.X - 0.6*n.R, n.Y - 0.6*n.R, n.X + 0.6*n.R, n.Y + 0.6*n.R})
		if !n.Quiet {
			taken = append(taken, b)
		}
	}
	for i := range m.Nodes {
		n := &m.Nodes[i]
		if !n.House {
			taken = append(taken, box{n.X - n.R, n.Y - n.R, n.X + n.R, n.Y + n.R})
		}
	}
	for i := range m.Nodes {
		n := &m.Nodes[i]
		if n.House {
			continue
		}
		n.Quiet = true
		width := float64(len([]rune(n.Short)))*8 + 2
		gap := n.R + 4
		for i, place := range []struct {
			dx, dy, start float64 // start is the left edge as a share of the width
			anchor        string
		}{{gap, 5, 0, "start"}, {-gap, 5, 1, "end"}, {0, gap + 11, 0.5, "middle"}, {0, -gap - 1, 0.5, "middle"}} {
			b := box{n.X + place.dx - place.start*width, n.Y + place.dy - 13, 0, n.Y + place.dy + 3}
			b.right = b.left + width
			fits := !m.Small && b.left >= 0 && b.right <= m.W && b.top >= 0 && b.bottom <= m.H && b.free(taken)
			if fits || i == 0 { // the first place is that of a quiet name
				n.TextX, n.TextY, n.Anchor = round(place.dx), round(place.dy), place.anchor
			}
			if fits {
				taken, n.Quiet = append(taken, b), false
				break
			}
		}
	}
}
