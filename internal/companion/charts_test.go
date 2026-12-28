package companion

import (
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"overgeared-codex/internal/novel"
)

// binds is an event that binds a subject to an object.
func binds(kind, subject, object, change, label string) novel.CheckedEvent {
	e := event(kind, subject, object, subject+" and "+object+".")
	e.Change, e.Label = change, label
	return e
}

func fight(winner, loser string) novel.CheckedEvent {
	return event("combat", winner, loser, winner+" wins.", novel.Value{Attribute: "outcome", Value: "won", Kind: novel.Absolute})
}

func power(item, value string) novel.CheckedEvent {
	return event("stat", item, "", item+" hits.", novel.Value{Attribute: "attack power", Value: value, Kind: novel.Absolute})
}

func in(n int, entities []novel.CheckedEntity, events ...novel.CheckedEvent) novel.Extraction {
	return novel.Extraction{Chapter: n, Entities: entities, Events: events}
}

// filled adds the chapters that are missing, which say nothing.
func filled(chapters ...novel.Extraction) []novel.Extraction {
	var all []novel.Extraction
	for _, c := range chapters {
		for len(all)+1 < c.Chapter {
			all = append(all, novel.Extraction{Chapter: len(all) + 1})
		}
		all = append(all, c)
	}
	return all
}

// entityNamed returns the place of an entity in the view.
func entityNamed(t *testing.T, v *view, name string) int {
	t.Helper()
	for i, e := range v.entities {
		if e.Name == name {
			return i
		}
	}
	t.Fatalf("the view has no %s", name)
	return 0
}

func TestLife(t *testing.T) {
	osric, pell := entity("Osric", "character"), entity("Pell", "character")
	people := []novel.CheckedEntity{osric, pell, entity("Lanterns", "faction"), entity("Night Court", "faction"), entity("Salt Cloak", "item"), entity("Tin Horn", "item")}
	dead := event("status", "Osric", "", "Osric falls.")
	dead.Label = "dead"
	back := event("status", "Osric", "", "Osric is back.")
	back.Label = "revived"
	claimed := binds("item", "Osric", "Tin Horn", "has", "")
	claimed.Source = "speech"
	v := loaded(t, filled(
		in(1, people, level("Osric", "2", "Osric reaches 2."), binds("affiliation", "Osric", "Lanterns", "gains", "member"), binds("affiliation", "Osric", "Night Court", "has", "enemy")),
		in(3, people, fight("Osric", "Pell"), binds("item", "Osric", "Salt Cloak", "gains", "")),
		in(5, people, fight("Pell", "Osric"), dead, claimed),
		in(7, people, back, level("Osric", "4", "Osric reaches 4."), binds("affiliation", "Osric", "Lanterns", "loses", "member")),
		in(9, people, binds("item", "Osric", "Salt Cloak", "has", "")),
		in(11, people, level("Osric", "5", "Osric reaches 5.")),
	))
	i := entityNamed(t, v, "Osric")
	l := v.life(i, v.merged(v.state(i)), v.entries())
	if l == nil || l.Levels == nil || l.Bouts == nil {
		t.Fatalf("got the life %+v", l)
	}
	if len(l.Levels.Marks) != 3 {
		t.Errorf("got %d levels, want 3", len(l.Levels.Marks))
	}
	if len(l.Bouts.Columns) != 2 {
		t.Fatalf("got the columns %+v", l.Bouts.Columns)
	}
	won, lost := l.Bouts.Columns[0], l.Bouts.Columns[1]
	if won.From != 3 || won.Won != 1 || won.Lost != 0 || lost.From != 5 || lost.Won != 0 || lost.Lost != 1 || won.Up != lost.Down {
		t.Errorf("got the columns %+v", l.Bouts.Columns)
	}
	if len(l.Fates) != 2 || l.Fates[0].Back || l.Fates[0].X != 40 || !l.Fates[1].Back {
		t.Errorf("got the fates %+v", l.Fates)
	}
	// An enemy is not a side, and what ended stops at the chapter that says so.
	var sides, items []lifeSpan
	for _, lane := range l.Lanes {
		switch lane.Name {
		case "Factions":
			sides = lane.Spans
		case "Items":
			items = lane.Spans
		}
	}
	if len(sides) != 1 || sides[0].Text != "Lanterns" || !sides[0].Ended || sides[0].X != 0 || sides[0].To != 60 {
		t.Errorf("got the factions %+v", sides)
	}
	if len(items) != 2 || items[0].Text != "Salt Cloak" || items[0].Ended || items[0].X != 20 || items[0].To != 80 || items[0].Claim || !items[1].Claim {
		t.Errorf("got the items %+v", items)
	}

	// Pell has fights and nothing else, and an item has no life of its own.
	if p := entityNamed(t, v, "Pell"); v.life(p, v.state(p), v.entries()) == nil {
		t.Error("a fighter has no life")
	}
}

func TestLifeOnThePage(t *testing.T) {
	web := serveSaga(t)
	page := get(t, web+find(t, web, "3", "Osric")+"?show=life", 200)
	life := after(t, page, `id="life"`)
	inOrder(t, life, "Fights", "ch. 2: 0 won, 1 lost", "Deaths", "dead, ch. 2", `class="back"`, "revived, ch. 3", "Factions", "Lanterns")
	lacks(t, page, "Night Court", "Quillon", `class="trace"`)

	// Nothing but the chapters is known of Harl beside a tie to a person.
	harl := get(t, web+find(t, web, "3", "Harl")+"?show=life", 200)
	contains(t, harl, `class="trace"`)
	lacks(t, harl, `id="life"`)
	// An item keeps the chapters too.
	contains(t, get(t, web+find(t, web, "3", "Salt Cloak"), 200), `class="trace"`)
}

// court has two factions of three people each, one of them in both, and a
// third faction that is too small.
func court(chapters int) []novel.Extraction {
	var all []novel.Extraction
	names := []string{"Osric", "Pell", "Harl", "Maren", "Tobben", "Zaira"}
	entities := []novel.CheckedEntity{entity("Lanterns", "faction"), entity("Night Court", "faction"), entity("Salt Guild", "faction")}
	for _, name := range names {
		entities = append(entities, entity(name, "character"))
	}
	for n := 1; n <= chapters; n++ {
		all = append(all, in(n, entities,
			binds("affiliation", "Osric", "Lanterns", "has", "member"), binds("affiliation", "Pell", "Lanterns", "has", "member"), binds("affiliation", "Harl", "Lanterns", "has", "member"),
			binds("affiliation", "Harl", "Night Court", "has", "member"), binds("affiliation", "Maren", "Night Court", "has", "member"), binds("affiliation", "Tobben", "Night Court", "has", "member"),
			binds("affiliation", "Zaira", "Salt Guild", "has", "member"),
			binds("affiliation", "Lanterns", "Night Court", "has", "enemy")))
	}
	return all
}

func TestRealm(t *testing.T) {
	v := loaded(t, court(3))
	m := v.realm(false)
	if m == nil {
		t.Fatal("no map")
	}
	var got []string
	for _, n := range m.Nodes {
		got = append(got, n.Text)
		if n.X < 0 || n.X > m.W || n.Y < 0 || n.Y > m.H || math.IsNaN(n.X+n.Y) {
			t.Errorf("%s stands outside at %v, %v", n.Text, n.X, n.Y)
		}
		if n.Shared != (n.Text == "Harl") {
			t.Errorf("%s: shared is %v", n.Text, n.Shared)
		}
		if n.Quiet {
			t.Errorf("%s has no name, with all the room there is", n.Text)
		}
	}
	if len(got) != 7 || strings.Contains(strings.Join(got, " "), "Zaira") {
		t.Errorf("got the nodes %v", got)
	}
	if len(m.Ties) != 6 || len(m.Bonds) != 1 || m.Bonds[0].Class != "foe" {
		t.Errorf("got %d ties and the bonds %+v", len(m.Ties), m.Bonds)
	}
	// Whoever is in both stands nearer to each than the two are to each other.
	houses := math.Hypot(m.Nodes[0].X-m.Nodes[1].X, m.Nodes[0].Y-m.Nodes[1].Y)
	for _, n := range m.Nodes[2:] {
		if n.Shared && (math.Hypot(n.X-m.Nodes[0].X, n.Y-m.Nodes[0].Y) > houses || math.Hypot(n.X-m.Nodes[1].X, n.Y-m.Nodes[1].Y) > houses) {
			t.Errorf("%s is not between the factions", n.Text)
		}
	}
	// The map is the same every time, or the pages would jump.
	if again := loaded(t, court(3)).realm(false); !reflect.DeepEqual(m, again) {
		t.Error("the second map differs from the first")
	}
}

func TestRealmNeedsTwoFactions(t *testing.T) {
	web := serveSaga(t)
	lacks(t, get(t, web+"/4/factions", 200), "data-realm", "data-reset")
	lacks(t, get(t, web+"/4", 200), "data-realm")
}

func TestArms(t *testing.T) {
	items := []novel.CheckedEntity{entity("Tin Sword", "item"), entity("Moon Blade", "item"), entity("Salt Axe", "item"), entity("Ash Bow", "item"), entity("Paper Cloak", "item")}
	claim := power("Ash Bow", "9000")
	claim.Source = "speech"
	v := loaded(t, []novel.Extraction{
		in(1, items, power("Tin Sword", "20~25"), claim),
		in(2, items, power("Moon Blade", "1,500"), power("Salt Axe", "40")),
		in(3, items, power("Tin Sword", "3000"), power("Ash Bow", "1,600"), power("Paper Cloak", "+10%")),
	})
	var all []itemView
	for _, name := range []string{"Tin Sword", "Moon Blade", "Salt Axe", "Ash Bow", "Paper Cloak"} {
		all = append(all, v.item(entityNamed(t, v, name)))
	}
	a := v.arms(all)
	if a == nil || a.Count != 4 || len(a.Charts) != 3 {
		t.Fatalf("got %+v", a)
	}
	var got []string
	for _, m := range a.Charts[0].Arms {
		record := ""
		if m.Record {
			record = " record"
		}
		got = append(got, m.Entity.Name+" "+m.Said()+record)
	}
	// Each stands at the value of the chapter that states it first, whatever a
	// later chapter says.
	check(t, got, "Tin Sword 20 record", "Moon Blade 1,500 record", "Salt Axe 40", "Ash Bow 1,600 record")
	if v.arms(all[:2]) != nil {
		t.Error("two weapons make a chart")
	}
}

// A death that later chapters mention again is listed once, until its subject
// lives again.
func TestADeathIsListedOnce(t *testing.T) {
	osric := []novel.CheckedEntity{entity("Osric", "character")}
	is := func(label, source string) novel.CheckedEvent {
		e := event("status", "Osric", "", "Osric is "+label+".")
		e.Label, e.Source = label, source
		return e
	}
	v := loaded(t, filled(
		in(1, osric, is("dead", "speech")),
		in(2, osric, is("dead", "narration")),
		in(3, osric, is("dead", "narration")),
		in(4, osric, is("alive again", "narration")),
		in(5, osric, is("poisoned", "narration")),
		in(6, osric, is("destroyed", "system")),
	))
	var got []int
	for _, e := range v.entries() {
		if e.Sort == "deaths" {
			got = append(got, e.Chapter)
		}
	}
	if want := []int{1, 2, 4, 6}; !slices.Equal(got, want) {
		t.Errorf("got entries in the chapters %v, want %v", got, want)
	}
}
