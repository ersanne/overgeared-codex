package companion

import (
	"cmp"
	"hash/fnv"
	"slices"
	"strings"

	"overgeared-codex/internal/names"
)

// crestView is the crest of a faction, drawn for the codex. The outline says
// what sort of faction it is, and the colours are those of the faction that it
// is a part of. The rest only tells one from another.
type crestView struct {
	// Shape is the outline, Division what splits the field or empty, and Charge
	// the drawing on it, as emblems.html names them.
	Shape, Division, Charge string
	// Field and Metal are the colours.
	Field, Metal string
	// X, Y and Size place the charge on the outline.
	X, Y, Size int
}

var (
	crestFields    = []string{"crimson", "violet", "azure", "green", "sable", "ember", "rose", "teal"}
	crestMetals    = []string{"gold", "silver"}
	crestDivisions = []string{"", "pale", "bend", "fess", "chevron", "band", "quarters"}
)

// crestShapes places the charge on the outline of each sort: its left edge, its
// top and its size.
var crestShapes = map[string][3]int{"guild": {10, 12, 28}, "country": {12, 20, 24}, "church": {11, 20, 26}, "army": {11, 11, 26}, "order": {11, 15, 26},
	"family": {11, 15, 26}, "company": {11, 15, 26}, "people": {10, 14, 28}, "party": {12, 9, 24}, "other": {13, 17, 22}}

// charges says which drawing a word in the name of a faction calls for.
var charges = drawings(map[string]string{
	"anvil":  "overgeared anvil smith smithy blacksmith forge",
	"helmet": "knight guard soldier templar armored",
	"sword":  "sword blade swordsman",
	"arms":   "war warrior martial mercenary",
	"arrow":  "arrow archer ranger",
	"spear":  "spear lance lancer",
	"gun":    "artilleryman artillerymen cannon gun",
	"shield": "shield tanker watch protector",
	"dagger": "assassin thief rogue",
	"staff":  "magic magician mage wizard sorcerer elemental",
	"crown":  "royal imperial king queen emperor crown",
	"tome":   "academy university school library wisdom",
	"coin":   "merchant trading trade gold golden bank silver",
	"anchor": "navy fleet sailor pirate sea",
	"gear":   "development engineering machine workshop",
	"tower":  "tower castle fortress wall",
	"sun":    "sun light dawn heaven heavenly lamp",
	"moon":   "moon eclipse night twilight shadow dark darkness",
	"star":   "star comet zodiac",
	"flame":  "fire flame phoenix red",
	"frost":  "ice snow frost winter",
	"bolt":   "lightning thunder storm",
	"peak":   "mountain stone iron rock stonehide",
	"tree":   "tree forest wood elf elves life",
	"flower": "flower rose sakura lily violet",
	"dragon": "dragon draconian",
	"beast":  "wolf wolves tiger lion bear beast yak skunk dog",
	"snake":  "snake serpent",
	"wing":   "wing angel wind eagle hawk",
	"drop":   "blood vampire",
	"skull":  "death necromancer undead hell",
	"horns":  "demon demonkin orc evil devil",
	"eye":    "eye seer",
	"hammer": "hammer dwarf dwarves",
	"claws":  "claw fang",
})

// sortCharges are for a name without such a word.
var sortCharges = map[string][]string{
	"guild": {"arms", "star", "sword", "wing", "shield"}, "country": {"tower", "beast", "dragon", "sun", "wing"}, "church": {"sun", "eye", "flame", "star"},
	"army": {"helmet", "arms", "spear", "shield"}, "order": {"star", "eye", "tome", "moon"}, "family": {"flower", "ring", "beast", "tree"},
	"company": {"coin", "gear", "chest"}, "people": {"peak", "tree", "claws", "sun"}, "party": {"star", "arrow", "moon", "bolt"}, "other": {"star", "gem", "moon"},
}

// Crest returns the crest of the faction with the given ID.
func (v *view) Crest(id int64) crestView {
	i, ok := v.owner[id]
	if !ok {
		return crestOf(names.Entity{}, names.Entity{})
	}
	head := i
	if wholes := v.wholes(i); len(wholes) > 0 {
		head = wholes[len(wholes)-1]
	}
	return crestOf(v.entities[i], v.entities[head])
}

// crestOf draws a faction in the colours of another, or in its own.
func crestOf(e, colours names.Entity) crestView {
	c := crestView{Shape: e.Sort}
	if _, ok := crestShapes[c.Shape]; !ok {
		c.Shape = "other"
	}
	at := crestShapes[c.Shape]
	c.X, c.Y, c.Size = at[0], at[1], at[2]
	spelled := earliest(e)
	c.Division = pick(crestDivisions, "division", spelled[0])
	for _, name := range spelled {
		if c.Charge = lastDrawing(strings.ToLower(name), charges); c.Charge != "" {
			break
		}
	}
	if c.Charge == "" {
		c.Charge = pick(sortCharges[c.Shape], "charge", spelled[0])
	}
	of := earliest(colours)[0]
	c.Field, c.Metal = pick(crestFields, "field", of), pick(crestMetals, "metal", of)
	return c
}

// earliest returns the names of an entity in the order in which the chapters
// use them first. The most frequent one can change from chapter to chapter, and
// a crest should not.
func earliest(e names.Entity) []string {
	spelled := slices.Clone(e.Spellings)
	slices.SortFunc(spelled, func(a, b names.Spelling) int {
		return cmp.Or(cmp.Compare(a.First, b.First), cmp.Compare(a.Text, b.Text))
	})
	all := []string{}
	for _, s := range spelled {
		all = append(all, s.Text)
	}
	return append(all, e.Name)
}

// pick chooses by a name, always the same for the same one.
func pick(from []string, what, name string) string {
	h := fnv.New32a()
	h.Write([]byte(what + "\x00" + names.Of(name, "faction").Key))
	// The low bits of FNV follow the last letters, which many names share.
	n := h.Sum32()
	return from[(n^n>>15)%uint32(len(from))]
}
