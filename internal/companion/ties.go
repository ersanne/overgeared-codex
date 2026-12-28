package companion

import (
	"cmp"
	"math"
	"slices"
	"strings"

	"overgeared-codex/internal/fold"
)

// bond is what sort of tie a label names.
type bond string

const (
	kin        bond = "kin"
	fellowship bond = "fellowship"
	allegiance bond = "allegiance"
	enmity     bond = "enmity"
	otherBond  bond = "other"
)

// bonds is the order in which the sorts stand around the web.
var bonds = []bond{kin, fellowship, allegiance, enmity, otherBond}

// bondWords are the words in a label that tell the sort of a tie. The first
// sort that has a word of the label counts.
var bondWords = []struct {
	bond  bond
	words []string
}{
	{enmity, []string{"enemy", "enemies", "rival", "traitor", "target", "nemesis", "hostile"}},
	{kin, []string{"father", "mother", "son", "daughter", "brother", "sister", "wife", "husband", "child", "children", "parent", "parents",
		"family", "grandfather", "grandmother", "grandson", "granddaughter", "uncle", "aunt", "nephew", "niece", "cousin", "descendant",
		"ancestor", "sibling", "siblings", "twin", "fiancée", "fiancé", "son-in-law", "father-in-law", "daughter-in-law", "mother-in-law", "relative"}},
	{fellowship, []string{"friend", "friends", "disciple", "student", "master", "teacher", "mentor", "successor", "lover", "girlfriend", "boyfriend",
		"love", "companion", "colleague", "partner", "benefactor", "comrade", "admirer", "fan", "pet", "summon", "mount", "contractor", "guardian", "heir", "trainee"}},
	{allegiance, []string{"member", "members", "leader", "founder", "owner", "servant", "ally", "allies", "king", "queen", "knight", "knights", "lord", "lady",
		"representative", "subordinate", "follower", "ruler", "captain", "commander", "administrator", "noble", "prince", "princess", "vassal",
		"chief", "aide", "soldier", "soldiers", "subject", "manager", "chairman", "duke", "emperor", "empress", "protector", "director", "guard",
		"employee", "escort", "second-in-command", "player", "worshipper", "priest", "paladin", "earl", "marquis", "viscount", "baron", "citizen",
		"bodyguard", "slave", "loyalist", "pillar", "retainer", "tributary", "resident", "executive", "minister", "pope", "elder", "saintess", "affiliate"}},
}

func bondOf(label string) bond {
	words := strings.Fields(strings.ToLower(label))
	for _, b := range bondWords {
		if slices.ContainsFunc(words, func(w string) bool { return slices.Contains(b.words, w) }) {
			return b.bond
		}
	}
	return otherBond
}

// mutual are the labels that hold in both directions.
var mutual = []string{"friend", "ally", "enemy", "rival", "colleague", "partner", "lover", "companion", "comrade", "brother", "sister", "sibling", "cousin", "family"}

// maxTies is how many ties the web has room for.
const maxTies = 14

// webView is the drawing of whom an entity is tied to, in units of its
// viewBox. The entity itself is in the middle.
type webView struct {
	W, H, X, Y float64
	Name       string
	Nodes      []tieNode
	// Kinds are the sorts of ties that the web holds.
	Kinds []bond
	// More counts the ties without a place in the web.
	More int
}

type tieNode struct {
	refView
	// Label is what this one is to the entity in the middle. As is true if it is
	// the reverse.
	Label string
	As    bool
	Bond  bond
	Kind  string
	X, Y  float64
	// From is where the line leaves the middle, and To where it ends short of
	// the name.
	FromX, FromY, ToX, ToY float64
	Anchor                 string
	TextX, TextY           float64
	// Strong is true for the ties that the chapters state most.
	Strong bool
	// Claim is true if only characters say it.
	Claim bool
	count int
}

// Short is the name as far as the web has room for it.
func (n tieNode) Short() string {
	if r := []rune(n.Text); len(r) > 22 {
		return strings.TrimSpace(string(r[:21])) + "…"
	}
	return n.Text
}

// webKinds are the kinds of entities that have ties worth a drawing.
var webKinds = []string{"character", "monster", "faction"}

// web draws the ties of an entity that hold. It returns nil for fewer than
// three, which a list says as well.
func (v *view) web(i int, s fold.State) *webView {
	if !slices.Contains(webKinds, v.entities[i].Kind) {
		return nil
	}
	is, are := v.places(i, true), v.places(i, false)
	var nodes []tieNode
	add := func(groups []fold.Group, as bool) {
		for _, g := range groups {
			if g.Type != "affiliation" {
				continue
			}
			for _, l := range g.Links {
				if l.To.Entity < 0 || l.To.Entity == i || !slices.Contains(webKinds, v.entities[l.To.Entity].Kind) {
					continue
				}
				label := l.Label
				if bondOf(label) != enmity {
					if as {
						label = cmp.Or(is[l.To.Entity], label)
					} else {
						label = cmp.Or(are[l.To.Entity], label)
					}
				}
				n := tieNode{refView: v.Link(l.To), Label: label, As: as && !slices.Contains(mutual, strings.ToLower(label)), Bond: bondOf(label), Kind: v.entities[l.To.Entity].Kind, Claim: l.Claim, count: l.Count}
				at := slices.IndexFunc(nodes, func(have tieNode) bool { return have.ID == n.ID })
				switch {
				case at < 0:
					nodes = append(nodes, n)
				case n.count > nodes[at].count:
					n.count += nodes[at].count
					nodes[at] = n
				default:
					nodes[at].count += n.count
				}
			}
		}
	}
	add(s.Has, true)
	add(s.HeldBy, false)
	if len(nodes) < 3 {
		return nil
	}
	slices.SortStableFunc(nodes, func(x, y tieNode) int { return cmp.Compare(y.count, x.count) })
	w := &webView{W: 1000, H: 470, X: 500, Y: 235, Name: v.entities[i].Name}
	w.More = max(0, len(nodes)-maxTies)
	nodes = nodes[:min(len(nodes), maxTies)]
	for n := range nodes {
		nodes[n].Strong = n < 3 || nodes[n].count*2 >= nodes[0].count
	}
	slices.SortStableFunc(nodes, func(x, y tieNode) int {
		return cmp.Compare(slices.Index(bonds, x.Bond), slices.Index(bonds, y.Bond))
	})
	for n := range nodes {
		nodes[n].place(w, n, len(nodes))
		if !slices.Contains(w.Kinds, nodes[n].Bond) {
			w.Kinds = append(w.Kinds, nodes[n].Bond)
		}
	}
	w.Nodes = nodes
	return w
}

// place sets the n-th of count nodes on an ellipse around the middle. The
// nodes stand at even steps of height on both sides, so that their names have
// lines of their own.
func (t *tieNode) place(w *webView, n, count int) {
	const reachX, reachY = 285, 190
	right := (count + 1) / 2
	side, at, of := 1.0, n, right
	if n >= right {
		// Down the right side and up the left one.
		side, at, of = -1, count-1-n, count-right
	}
	share := 0.0
	if of > 1 {
		share = 2*float64(at)/float64(of-1) - 1
	}
	t.X = round(w.X + side*reachX*math.Sqrt(1-0.55*share*share))
	t.Y = round(w.Y + reachY*share)
	dx, dy := t.X-w.X, t.Y-w.Y
	length := math.Hypot(dx, dy)
	// The name in the middle takes more room to the sides than above.
	leave := 1 / math.Hypot(dx/length/105, dy/length/34)
	t.FromX, t.FromY = round(w.X+dx/length*leave), round(w.Y+dy/length*leave)
	t.ToX, t.ToY = round(t.X-dx/length*9), round(t.Y-dy/length*9)
	t.Anchor, t.TextX = "start", t.X+14
	if side < 0 {
		t.Anchor, t.TextX = "end", t.X-14
	}
	t.TextY = t.Y
}
