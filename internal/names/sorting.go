package names

import (
	"cmp"
	"slices"
	"strings"
)

// Sorts are the sorts of things that a kind has, in the order in which lists
// offer them. Beings have races instead.
var Sorts = map[string][]string{
	"item":    {"weapon", "armor", "accessory", "relic", "material", "consumable", "book", "tool", "creation", "other"},
	"place":   {"country", "city", "region", "dungeon", "building", "realm", "other"},
	"faction": {"guild", "country", "church", "army", "order", "family", "company", "people", "party", "other"},
	"skill":   {"attack", "defense", "support", "healing", "control", "movement", "summoning", "crafting", "perception", "mastery", "other"},
	"class":   {"warrior", "knight", "archer", "assassin", "magician", "priest", "summoner", "crafter", "profession", "cultivator", "rank", "other"},
	"other":   {"people", "event", "work", "system", "technique", "thing", "other"},
}

// The fields of a Sorting.
const (
	// AsSort says what sort of its kind a thing is, such as a weapon.
	AsSort = "sort"
	// AsRace says of which race somebody is, or a whole people. A branch of a
	// race stands after it and a slash, as in "elf/wood elf".
	AsRace = "race"
	// AsMember says that somebody belongs to a faction, which the value names. A
	// name that is a value of this field stands for a faction.
	AsMember = "member"
	// AsPart says that a place or a faction belongs to another, which the value
	// names: the knights of a kingdom, or a city to the country that rules it.
	// It has one at a time.
	AsPart = "part"
	// AsIn says that a place or a faction lies in another, which the value
	// names: a building in a city, or a country on a continent. It has one at a
	// time.
	AsIn = "in"
	// AsWorld says in which of the Worlds a faction is.
	AsWorld = "world"
)

// Earth is the world in which the game is played, and Game the one inside it.
// What nothing is said about is in the game.
const (
	Earth = "earth"
	Game  = "game"
)

// Worlds are the values of AsWorld.
var Worlds = []string{Game, Earth}

// former starts the label of what somebody was before.
const former = "former"

// Sorting is what somebody decided about a name beyond the entity that it
// belongs to: its sort, a race, a faction, what it lies in or belongs to, or
// its world. A name can have several races and factions, and one sort.
type Sorting struct {
	Name
	Field string `json:"field"`
	Value string `json:"value"`
	// ValueFamily is the family of the name in the value of a link. The chapters
	// call a country a place or a faction, so the kind would not tell which
	// entity it is. Empty stands for a faction.
	ValueFamily string `json:"valueFamily,omitempty"`
	// Label qualifies the value: "half" for a race, or the rank in a faction.
	// With "former" in front it is over.
	Label string `json:"label,omitempty"`
	// From is the chapter that states it, which can be a reveal. A sort reveals
	// nothing and has 0.
	From int    `json:"from,omitempty"`
	By   string `json:"by"`
}

// Former reports whether it is said to be over.
func (s Sorting) Former() bool { return over(s.Label) }

func over(label string) bool { return label == former || strings.HasPrefix(label, former+" ") }

// Compare orders sortings by the name, the field, the chapter and the value.
func (s Sorting) Compare(o Sorting) int {
	return cmp.Or(compareNames(s.Name, o.Name), cmp.Compare(s.Field, o.Field), cmp.Compare(s.From, o.From), cmp.Compare(s.Value, o.Value))
}

// Sort returns all with the given sortings. For each name and field that these
// have, they replace what there was. What a person said is only replaced by a
// person.
func Sort(all []Sorting, sortings ...Sorting) []Sorting {
	type about struct {
		Name
		field string
	}
	byPerson := map[about]bool{}
	for _, s := range all {
		if s.By == ByPerson {
			byPerson[about{s.Name, s.Field}] = true
		}
	}
	replaced := map[about]bool{}
	var added []Sorting
	for _, s := range sortings {
		if at := (about{s.Name, s.Field}); s.By == ByPerson || !byPerson[at] {
			replaced[at] = true
			added = append(added, s)
		}
	}
	all = slices.DeleteFunc(slices.Clone(all), func(s Sorting) bool { return replaced[about{s.Name, s.Field}] })
	all = append(all, added...)
	slices.SortStableFunc(all, Sorting.Compare)
	return slices.Compact(all)
}

// Unsort returns all without what is said about a field of the names.
func Unsort(all []Sorting, field string, of ...Name) []Sorting {
	return slices.DeleteFunc(slices.Clone(all), func(s Sorting) bool { return s.Field == field && slices.Contains(of, s.Name) })
}

// Race is a race of an entity.
type Race struct {
	// Name is the race, with the race before it if it is a branch of one.
	Name string
	// Label is empty, "half" or "former".
	Label string
	From  int
}

// Own is the race without the one that it is a branch of.
func (r Race) Own() string { return r.Name[strings.LastIndex(r.Name, "/")+1:] }

// Former reports whether somebody is said to be of the race no more.
func (r Race) Former() bool { return over(r.Label) }

// Within reports whether a race is the other or a branch of it.
func Within(race, other string) bool { return race == other || strings.HasPrefix(race, other+"/") }

// Sort takes what was decided about the names beyond their entities.
func (b *Book) Sort(sortings []Sorting) {
	b.sortings, b.factions = map[Name][]Sorting{}, map[string]string{}
	for _, s := range sortings {
		b.sortings[s.Name] = append(b.sortings[s.Name], s)
		if s.Field == AsMember {
			b.factions[Of(s.Value, "faction").Key] = s.Value
		}
	}
}

// sort adds what was decided about the names of an entity, as far as chapter
// upto states it.
func (b *Book) sort(e *Entity, upto int) {
	for _, id := range e.Names {
		if name := b.factions[id.Key]; name != "" {
			e.Kind, e.Name = "faction", name
			break
		}
	}
	var races []Race
	links := map[string][]Sorting{}
	for _, id := range e.Names {
		for _, s := range b.sortings[id] {
			switch {
			case s.From > upto:
			case s.Field == AsSort && e.Sort == "" && slices.Contains(Sorts[e.Kind], s.Value):
				e.Sort = s.Value
			case s.Field == AsRace:
				races = append(races, Race{s.Value, s.Label, s.From})
			case s.Field == AsMember:
				e.Member = append(e.Member, s)
			case IsLink(s.Field) && Links(e.Kind):
				links[s.Field] = append(links[s.Field], s)
			case s.Field == AsWorld && e.Kind == "faction":
				e.Earth = e.Earth || s.Value == Earth
			}
		}
	}
	e.Part, e.Lies = holding(links[AsPart]), holding(links[AsIn])
	slices.SortStableFunc(races, func(x, y Race) int { return cmp.Compare(x.From, y.From) })
	slices.SortStableFunc(e.Member, func(x, y Sorting) int { return cmp.Compare(x.From, y.From) })
	for i, r := range races {
		// A later statement about the race replaces an earlier one, and so does
		// one about a branch of it that holds as well.
		if slices.ContainsFunc(races[i+1:], func(o Race) bool { return o.Name == r.Name }) ||
			slices.ContainsFunc(races, func(o Race) bool { return o.Name != r.Name && o.Label == r.Label && Within(o.Name, r.Name) }) {
			continue
		}
		e.Races = append(e.Races, r)
	}
	// What somebody is stands before what they were.
	slices.SortStableFunc(e.Races, func(x, y Race) int {
		switch {
		case x.Former() == y.Former():
			return 0
		case x.Former():
			return 1
		}
		return -1
	})
}
