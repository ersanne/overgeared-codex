// Package demo makes up a novel of the size and messiness of a real one, so
// that the companion can be built and looked at without the text of any.
package demo

import (
	"cmp"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"

	"overgeared-codex/internal/names"
	"overgeared-codex/internal/novel"
)

// Novel returns the results of chapters 1 to chapters, without the few that
// are missing. It returns the same novel every time, and a shorter one is the
// start of a longer one.
func Novel(chapters int) []novel.Extraction {
	g := newGenerator()
	var out []novel.Extraction
	for n := 1; n <= chapters; n++ {
		if !slices.Contains(missing, n) {
			out = append(out, g.chapter(n))
		}
	}
	return out
}

// Decisions returns what a person would have said about the second names in
// the novel.
func Decisions() []names.Decision {
	same := func(a, b string, from int) names.Decision {
		return names.Decision{Pair: names.NewPair(names.Of(a, "character"), names.Of(b, "character")),
			Verdict: names.Same, From: from, Seen: from, By: names.ByPerson}
	}
	return []names.Decision{
		// The story reveals who Nightjar is.
		same("Ilse Varn", "Nightjar", 233),
		// A nickname gives nothing away.
		same("Tobin Hale", "Red Lance", 0),
	}
}

// Sortings returns what a person would have said about the sorts of things and
// the races of people in the novel.
func Sortings() []names.Sorting {
	var all []names.Sorting
	add := func(kind, field, value, label string, from int, of ...string) {
		for _, name := range of {
			all = append(all, names.Sorting{Name: names.Of(name, kind), Field: field, Value: value, Label: label, From: from, By: names.ByPerson})
		}
	}
	add("item", names.AsSort, "weapon", "", 0, "Halden's Maul", "Saltglass Bow", "Redthorn Lance", "Stonehide Cleaver")
	add("item", names.AsSort, "tool", "", 0, "Ember Hammer", "Pilgrim's Lantern", "Cinder Compass", "Cogwork Satchel")
	add("item", names.AsSort, "armor", "", 0, "Thornmail")
	add("item", names.AsSort, "accessory", "", 0, "Greywater Signet")
	add("item", names.AsSort, "relic", "", 0, "Tideglass Orb")
	add("place", names.AsSort, "city", "", 0, "Saltmere", "Greywater", "Vantry")
	add("place", names.AsSort, "region", "", 0, "Hollow Ford", "The Cinder Pass", "Glasswood", "Morrowfen", "The Pale Stair")
	add("place", names.AsSort, "dungeon", "", 0, "Kettle Deep")
	add("faction", names.AsSort, "guild", "", 0, "Ninth Anvil Guild")
	add("faction", names.AsSort, "company", "", 0, "Oru Trading House")
	add("faction", names.AsSort, "order", "", 0, "Order of the Pale Lamp")
	add("faction", names.AsSort, "people", "", 0, "Stonehide Clans")
	link := func(field, kind, outer, outerKind string, from int, of ...string) {
		add(kind, field, outer, "", from, of...)
		for i := len(all) - len(of); i < len(all); i++ {
			all[i].ValueFamily = names.Of(outer, outerKind).Family
		}
	}
	link(names.AsIn, "place", "Morrowfen", "place", 0, "Saltmere", "Kettle Deep")
	link(names.AsPart, "place", "Stonehide Clans", "faction", 0, "Hollow Ford")
	link(names.AsIn, "faction", "Greywater", "place", 0, "Oru Trading House")
	add("character", names.AsRace, "human", "", 0, lead, "Pell Ostrander", "Tobin Hale", "Duke Arvend")
	add("character", names.AsRace, "giant/hill giant", "", 131, "Brakk")
	add("character", names.AsRace, "selkie", "half", 330, "Nyssa Brell")
	add("character", names.AsMember, "Ninth Anvil Guild", "1st", 176, lead)
	add("character", names.AsMember, "Ninth Anvil Guild", "4th", 120, "Pell Ostrander")
	slices.SortStableFunc(all, names.Sorting.Compare)
	return all
}

// generator holds what carries over from one chapter to the next.
type generator struct {
	rng    *rand.Rand
	people []*character
	items  []string // the holder of each item, or ""
	levels map[string]int
	// forced lists who a chapter must have, because something happens to them.
	forced map[int][]string
	used   map[string]bool // names of minor characters and monsters
	minors []minor
	place  string

	// The chapter that is being written.
	n        int
	here     []*character
	entities []novel.CheckedEntity
	events   []novel.CheckedEvent
	at       map[string]int // the index of each listed entity
	// fixed marks the events that no check finds a problem with.
	fixed map[int]bool
}

type character struct {
	person
	level int
	// left counts the chapters until the character comes or goes.
	left    int
	present bool
	// called is the name the current chapter uses.
	called string
}

type minor struct {
	name, kind, about string
	named             bool
	until             int
}

func newGenerator() *generator {
	g := &generator{
		rng:    rand.New(rand.NewPCG(9, 412)),
		items:  make([]string, len(items)),
		levels: map[string]int{},
		forced: map[int][]string{},
		used:   map[string]bool{},
	}
	for _, p := range cast {
		g.people = append(g.people, &character{person: p, level: p.level})
		g.forced[p.first] = append(g.forced[p.first], p.name)
	}
	for _, m := range milestones {
		g.forced[m.chapter] = append(g.forced[m.chapter], m.who)
	}
	for _, t := range ties {
		g.forced[t.chapter] = append(g.forced[t.chapter], t.who, t.to)
	}
	for _, q := range quests {
		g.forced[q.from] = append(g.forced[q.from], q.who)
		g.forced[q.until] = append(g.forced[q.until], q.who)
	}
	for _, it := range items {
		for _, h := range it.hands {
			g.forced[h.chapter] = append(g.forced[h.chapter], h.from, h.to)
		}
	}
	return g
}

func (g *generator) chance(p float64) bool { return g.rng.Float64() < p }

// between returns a number from low to high, both included.
func (g *generator) between(low, high int) int { return low + g.rng.IntN(high-low+1) }

func pick[T any](g *generator, from []T) T { return from[g.rng.IntN(len(from))] }

func (g *generator) chapter(n int) novel.Extraction {
	g.n, g.entities, g.events = n, nil, nil
	g.at, g.fixed = map[string]int{}, map[int]bool{}

	var here []*character
	for _, c := range g.people {
		if g.attends(c) {
			here = append(here, c)
		}
	}
	g.here = here
	g.setting()
	for _, c := range here {
		g.appear(c)
	}
	g.changes()
	g.quests()
	for _, c := range here {
		g.deeds(c)
	}
	g.meetings(here)
	g.strangers(here)
	g.flag()
	return novel.Extraction{Chapter: n, Model: "demo", Prompt: "demo", Entities: g.entities, Events: g.events}
}

// attends moves the character's coming and going on by a chapter and reports
// whether the chapter has them.
func (g *generator) attends(c *character) bool {
	if g.n < c.first {
		return false
	}
	forced := g.n == c.first || slices.Contains(g.forced[g.n], c.name)
	if c.name == lead {
		return g.chance(0.92) || forced
	}
	if c.left == 0 {
		c.present = !c.present
		if c.present {
			c.left = g.between(4, 22)
		} else {
			c.left = g.between(8, 40)
		}
	}
	c.left--
	return c.present && g.chance(0.75) || forced
}

// appear lists a recurring character under the name that this chapter uses.
func (g *generator) appear(c *character) {
	c.called = c.name
	var aliases []string
	if c.alias != "" && g.n >= c.aliasFrom {
		switch {
		case g.n != c.first && !slices.Contains(g.forced[g.n], c.name) && g.chance(0.25):
			c.called = c.alias
		case g.n >= c.linkFrom && (g.n == c.linkFrom || g.chance(0.3)):
			aliases = []string{c.alias}
		}
	}
	about := c.about
	if c.called == c.alias {
		about = "Someone known as " + c.alias + "."
	} else if g.n != c.first && g.chance(0.5) {
		about = ""
	}
	g.list(c.called, "character", true, about)
	if len(aliases) > 0 {
		g.entities[g.at[c.called]].Aliases = aliases
	}
}

// list adds an entity to the chapter unless it is there.
func (g *generator) list(name, kind string, named bool, about string) {
	if _, ok := g.at[name]; ok {
		return
	}
	g.at[name] = len(g.entities)
	g.entities = append(g.entities, novel.CheckedEntity{Entity: novel.Entity{
		Name: name, Named: named, Kind: kind, Aliases: []string{}, Description: about}})
}

// event adds an event, worded by one of the lines of the given sort, and
// returns it for further fields. The caller lists the entities it names.
func (g *generator) event(sort, kind, subject, object, source, value string, values ...novel.Value) *novel.CheckedEvent {
	l := pick(g, lines[sort])
	fill := strings.NewReplacer("{s}", subject, "{o}", object, "{v}", value)
	change := "none"
	if object != "" && slices.Contains(novel.LinkTypes, kind) {
		change = cmp.Or(turns[sort], "has")
	}
	speaker := ""
	if source == "speech" {
		speaker = g.speaker(subject)
	}
	g.events = append(g.events, novel.CheckedEvent{Event: novel.Event{
		Type: kind, Subject: subject, Object: object, Change: change, Label: labels[kind], Values: values, Source: source, Speaker: speaker, Time: "now",
		Summary: capitalize(fill.Replace(l.summary)), Evidence: capitalize(fill.Replace(l.quote))}})
	return &g.events[len(g.events)-1]
}

// speaker returns who in the chapter says something about somebody.
func (g *generator) speaker(about string) string {
	for _, c := range g.here {
		if c.called != about {
			return c.called
		}
	}
	const other = "a passer-by"
	g.list(other, "character", false, "Somebody the chapter does not name.")
	return other
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func absolute(attribute, value string) novel.Value {
	return novel.Value{Attribute: attribute, Value: value, Kind: novel.Absolute}
}

func change(attribute, value string) novel.Value {
	return novel.Value{Attribute: attribute, Value: value, Kind: novel.Change}
}

func effect(attribute, value string) novel.Value {
	return novel.Value{Attribute: attribute, Value: value, Kind: novel.Effect}
}

// setting lists the place where the chapter happens.
func (g *generator) setting() {
	var open []place
	for _, p := range places {
		if p.first <= g.n {
			open = append(open, p)
		}
	}
	latest := open[len(open)-1]
	switch {
	case latest.first == g.n:
		g.place = latest.name
	case g.place == "" || g.chance(0.07):
		g.place = pick(g, open).name
	}
	about := ""
	for _, p := range open {
		if p.name == g.place && g.chance(0.4) {
			about = p.about
		}
	}
	g.list(g.place, "place", true, about)
	if g.chance(0.12) {
		g.event("lore place", "lore", g.place, "", "narration", "")
	}
}

// changes writes what this chapter brings for good: milestones, ties, and items
// that change hands.
func (g *generator) changes() {
	for _, m := range milestones {
		if m.chapter != g.n {
			continue
		}
		who := g.named(m.who)
		switch m.kind {
		case "status":
			// The object is what happens, and not an entity.
			g.event("status", m.kind, who, m.object, "narration", "").Object = ""
		case "affiliation":
			g.list(m.object, "faction", true, factions[m.object])
			g.event("affiliation", m.kind, who, m.object, "narration", "")
		default:
			g.list(m.object, m.kind, true, "")
			g.event(m.kind+" gained", m.kind, who, m.object, "system", "")
			if m.kind == "class" {
				g.person(m.who).class = m.object
			}
		}
		g.fixed[len(g.events)-1] = true
	}
	for _, t := range ties {
		if t.chapter == g.n {
			g.event("tie", "affiliation", g.named(t.who), g.named(t.to), "narration", t.label).Label = t.label
			g.fixed[len(g.events)-1] = true
		}
	}
	for i, it := range items {
		for _, h := range it.hands {
			if h.chapter != g.n {
				continue
			}
			g.list(it.name, "item", true, it.about)
			if h.from != "" {
				sort := "item lost"
				if h.to != "" {
					sort = "item given"
				}
				g.event(sort, "item", g.named(h.from), it.name, "narration", "")
				g.fixed[len(g.events)-1] = true
			}
			if h.to != "" {
				g.event("item obtained", "item", g.named(h.to), it.name, "system", "")
				g.fixed[len(g.events)-1] = true
				g.describe(i)
			}
			g.items[i] = h.to
		}
	}
}

// quests writes the quests that are given or come to an end in this chapter.
func (g *generator) quests() {
	for _, q := range quests {
		if q.from != g.n && q.until != g.n {
			continue
		}
		g.list(q.name, "quest", true, q.about)
		if q.from != g.n {
			g.event(q.end, "quest", g.named(q.who), q.name, "system", "")
			g.fixed[len(g.events)-1] = true
			continue
		}
		g.event("quest given", "quest", g.named(q.who), q.name, "system", "")
		g.fixed[len(g.events)-1] = true
		g.event("quest stat", "stat", q.name, "", "system", q.difficulty, absolute("difficulty", q.difficulty))
	}
}

func (g *generator) person(name string) *character {
	return g.people[slices.IndexFunc(g.people, func(c *character) bool { return c.name == name })]
}

// named returns what the chapter calls a recurring character that it has.
func (g *generator) named(name string) string { return g.person(name).called }

// deeds writes what a character does and what is said about them.
func (g *generator) deeds(c *character) {
	debut := g.n == c.first
	if c.name == lead {
		g.leadLevel(c)
	} else {
		g.level(c, debut)
	}
	if debut || g.chance(0.06) {
		g.list(c.class, "class", true, "")
		source := "narration"
		if g.chance(0.3) {
			source = "speech"
		}
		g.event("class", "class", c.called, c.class, source, "")
	}
	for _, name := range c.skills {
		s := skills[name]
		from := max(s.from, c.first)
		// The second to have Ember Strike learns it later than the first.
		if name == "Ember Strike" && c.name != lead {
			from = 70
		}
		if g.n < from {
			continue
		}
		learns := g.n == from
		if !learns && !g.chance(0.5/float64(len(c.skills))) {
			continue
		}
		g.list(name, "skill", true, s.about)
		if learns {
			g.event("skill learned", "skill", c.called, name, "system", "")
		} else {
			g.event("skill", "skill", c.called, name, "narration", "")
		}
		if learns || g.chance(0.25) {
			g.skillStats(c, name)
		}
		if g.chance(0.05) {
			g.event("skill lore", "lore", name, "", "system", s.rarity, absolute("rating", s.rarity))
		}
	}
	for i, it := range items {
		if g.items[i] != c.name {
			continue
		}
		if g.chance(0.12) {
			g.list(it.name, "item", true, "")
			g.event("item", "item", c.called, it.name, "narration", "")
		}
		if g.chance(0.04) {
			g.describe(i)
		}
	}
}

// leadLevel states the level of the lead. It only rises, unevenly, from 4 in
// chapter 1 to about 190 in chapter 412.
func (g *generator) leadLevel(c *character) {
	target := 4 + 186*float64(g.n-1)/411 + 4*math.Sin(float64(g.n-1)/19)
	stated := g.n == 1 || g.n == 412 || g.chance(0.3)
	if stated {
		if g.n > 1 {
			c.level = max(c.level, int(target)+g.between(0, 2))
		}
		sort, source := "level system", "system"
		if g.chance(0.25) {
			sort, source = "level narration", "narration"
		}
		v := strconv.Itoa(c.level)
		g.event(sort, "stat", c.called, "", source, v, absolute("level", v))
		if g.n == 1 {
			g.fixed[len(g.events)-1] = true
		}
	}
	switch {
	case !stated && g.chance(0.07):
		v := "+" + strconv.Itoa(g.between(1, 3))
		g.event("level delta", "stat", c.called, "", "system", v, change("level", v))
	case c.level >= 30 && g.chance(0.04):
		v := fmt.Sprintf("over %d", (c.level-1)/10*10)
		g.event("level narration", "stat", c.called, "", "narration", v, absolute("level", v))
	}
	if g.n > 20 && g.chance(0.04) {
		v := strconv.Itoa(max(1, c.level+g.between(-30, 15)))
		g.event("level speech", "stat", c.called, "", "speech", v, absolute("level", v))
	}
	if g.chance(0.07) {
		g.window(c)
	}
	if g.n > 20 && g.chance(0.05) {
		var values []novel.Value
		var text []string
		for _, attribute := range []string{"strength", "attack power"} {
			v := "+" + strconv.Itoa(g.between(2, 25))
			values = append(values, change(attribute, v))
			text = append(text, attribute+" "+v)
		}
		g.event("window", "stat", c.called, "", "system", strings.Join(text, ", "), values...)
	}
	if g.n > 40 && g.chance(0.035) {
		v := strconv.Itoa(2 * c.level * g.between(9, 11))
		g.event("trance", "stat", c.called, "", "system", v, absolute("strength", v)).Temporary = "Forge Trance"
	}
}

// window is a status window of the lead with several attributes.
func (g *generator) window(c *character) {
	var values []novel.Value
	var text []string
	for i, attribute := range []string{"strength", "stamina", "agility", "dexterity"} {
		v := strconv.Itoa(c.level*(9-i) + 12)
		values = append(values, absolute(attribute, v))
		text = append(text, capitalize(attribute)+": "+v)
	}
	g.event("window", "stat", c.called, "", "system", strings.Join(text, " "), values...)
}

// level states the level of another recurring character now and then.
func (g *generator) level(c *character, debut bool) {
	if c.person.level == 0 {
		return
	}
	now := c.person.level + int(c.rate*float64(g.n-c.first))
	if !(debut && !c.claimed) && !g.chance(0.14) {
		return
	}
	c.level = max(c.level, now)
	sort, source := "level system", "system"
	switch {
	case c.claimed:
		sort, source = "level speech", "speech"
	case g.chance(0.4):
		sort, source = "level narration", "narration"
	case g.chance(0.1):
		sort, source = "level speech", "speech"
	}
	v := strconv.Itoa(c.level)
	if c.claimed {
		v = strconv.Itoa(c.level + g.between(-12, 25))
	}
	g.event(sort, "stat", c.called, "", source, v, absolute("level", v))
}

// skillStats describes the character's own version of a skill.
func (g *generator) skillStats(c *character, name string) {
	key := c.name + "/" + name
	g.levels[key] += g.between(1, 2)
	level := g.levels[key]
	values := []novel.Value{
		absolute("level", strconv.Itoa(level)),
		absolute("damage", fmt.Sprintf("+%d%%", 20+15*level)),
		absolute("mana cost", strconv.Itoa(30+10*level)),
		absolute("cooldown", fmt.Sprintf("%d seconds", max(5, 60-3*level))),
	}
	var text []string
	for _, v := range values {
		text = append(text, v.Attribute+" "+v.Value)
	}
	// The lines name the owner where those of other events name the object.
	e := g.event("skill stat", "stat", name, c.called, "system", strings.Join(text, ", "), values...)
	e.Object, e.Owner = "", c.called
}

// describe states the numbers of an item as it is in this chapter.
func (g *generator) describe(i int) {
	it := items[i]
	var now grade
	for _, gr := range it.grades {
		if gr.from <= g.n {
			now = gr
		}
	}
	g.list(it.name, "item", true, it.about)
	durability := 100 + now.power/5
	values := []novel.Value{
		absolute("rating", now.rating),
		absolute(it.power, strconv.Itoa(now.power)),
		absolute("durability", fmt.Sprintf("%d/%d", durability-g.between(0, 40), durability)),
		absolute("required level", strconv.Itoa(it.required)),
		absolute("weight", strconv.Itoa(it.weight)),
		effect("strength", fmt.Sprintf("+%d", now.power/20)),
	}
	var text []string
	for _, v := range values {
		text = append(text, capitalize(v.Attribute)+": "+v.Value)
	}
	g.event("item stat", "stat", it.name, "", "system", strings.Join(text, " "), values...)
}

// meetings writes what happens between recurring characters.
func (g *generator) meetings(here []*character) {
	if len(here) == 0 {
		return
	}
	if c := g.person("Sister Calla"); slices.Contains(here, c) && g.chance(0.12) {
		g.list("Dawn Warden", "class", true, "")
		g.event("vigil", "class", c.called, "Dawn Warden", "narration", "").Temporary = "Dawn Vigil"
	}
	if g.chance(0.1) {
		c := pick(g, here)
		other := pick(g, places)
		if other.first <= g.n {
			g.list(other.name, "place", true, "")
			sort, time := "past", "past"
			if g.chance(0.5) {
				sort, time = "hypothetical", "hypothetical"
			}
			g.event(sort, "lore", c.called, other.name, "narration", "").Time = time
		}
	}
	if len(here) < 2 {
		return
	}
	order := g.rng.Perm(len(here))
	a, b := here[order[0]], here[order[1]]
	if g.chance(0.09) {
		outcome := pick(g, []string{"won", "won", "lost", "draw", "unresolved"})
		g.event("combat "+outcome, "combat", a.called, b.called, "narration", "", absolute("outcome", outcome))
	}
	if g.chance(0.09) {
		source := "speech"
		if g.chance(0.35) {
			source = "narration"
		}
		g.event("comparison", "comparison", a.called, b.called, source, "")
	}
	if g.chance(0.06) {
		v := strconv.Itoa(g.between(10, 90))
		g.event("affinity", "stat", a.called, b.called, "system", v, absolute("affinity", v))
	}
	if g.chance(0.05) {
		name := pick(g, []string{"Ninth Anvil Guild", "Oru Trading House", "The Greywater Court", "Saltmere Watch"})
		g.list(name, "faction", true, factions[name])
		g.event("lore faction", "lore", name, "", "narration", "")
	}
}

// strangers lists the minor characters and monsters, who stay for one to
// three chapters, and what happens with them.
func (g *generator) strangers(here []*character) {
	g.minors = slices.DeleteFunc(g.minors, func(m minor) bool { return m.until < g.n })
	for range 2 {
		if g.chance(0.22) {
			g.minors = append(g.minors, g.stranger())
		}
	}
	for _, m := range g.minors {
		g.list(m.name, m.kind, m.named, m.about)
		if len(here) == 0 {
			continue
		}
		c := pick(g, here)
		switch {
		case m.kind == "monster" && g.chance(0.7):
			outcome := pick(g, []string{"won", "won", "won", "won", "lost", "unresolved"})
			g.event("combat "+outcome, "combat", c.called, m.name, "narration", "", absolute("outcome", outcome))
			if g.chance(0.4) {
				v := strconv.Itoa(max(1, c.level+g.between(-8, 20)))
				g.event("level system", "stat", m.name, "", "system", v, absolute("level", v))
			}
		case m.kind == "character" && g.chance(0.2):
			g.event("comparison", "comparison", c.called, m.name, "speech", "")
		}
	}
}

// stranger makes up a minor character or monster. A name is not used twice.
func (g *generator) stranger() minor {
	m := minor{kind: "character", named: true, until: g.n + g.between(0, 2)}
	switch r := g.rng.Float64(); {
	case r < 0.15:
		m.name, m.named = pick(g, unnamed), false
		m.about = "Somebody the chapter does not name."
		return m
	case r < 0.55:
		m.kind, m.about = "monster", "A beast that attacks travellers."
		m.name = pick(g, beastTraits) + " " + pick(g, beasts)
		// The kinds of beasts are few, so one can come back.
		return m
	}
	m.about = "Somebody met near " + g.place + "."
	for m.name == "" || g.used[m.name] {
		m.name = pick(g, firstNames) + " " + pick(g, lastNames)
	}
	g.used[m.name] = true
	return m
}

// flag marks a small share of the chapter as the checks would.
func (g *generator) flag() {
	for i := range g.entities {
		e := &g.entities[i]
		if !e.Named || !g.chance(0.025) {
			continue
		}
		if len(e.Aliases) > 0 {
			e.Problems = []string{novel.AliasProblem(e.Aliases[0])}
		} else if g.n > 1 && !slices.ContainsFunc(g.people, func(c *character) bool { return c.first == g.n && c.name == e.Name }) {
			e.Problems = []string{novel.NameProblem}
		}
	}
	for i := range g.events {
		if !g.fixed[i] && g.chance(0.025) {
			g.events[i].Problems = []string{"evidence not in chapter"}
		}
	}
}
