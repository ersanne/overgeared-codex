// Package names decides which names in different chapters belong to the same
// entity.
//
// A name is never joined to another on a guess: two entries for one
// character are easy to spot, while one entry that mixes two characters is
// not.
package names

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"overgeared-codex/internal/textmatch"
)

// Name identifies a name across chapters, without regard to typography,
// articles and labels.
type Name struct {
	Key string `json:"key"`
	// Family separates names that are spelled alike and mean different
	// things, such as a goddess and the church named after her.
	Family string `json:"family"`
}

// The extractor calls a sword that turns into a person an item in one
// chapter and a character in another, and a country a place or a faction. A
// family holds the kinds that mix like this.
var families = map[string]string{
	"character": "being", "monster": "being", "item": "being",
	"place": "place", "faction": "place",
	"skill": "skill",
	"class": "rank", "title": "rank",
	// Results of older prompts file quests under other.
	"quest": "other", "other": "other",
}

// Narrator is what the extractor calls a first-person narrator whose name
// the chapter does not give. It says nothing about who that is: another
// chapter can have another narrator.
var Narrator = Name{Key: "narrator", Family: "being"}

const unsettled = "narrator of chapter "

// narratorOf returns the name of the narrator of one chapter, for as long as
// nobody has said who it is.
func narratorOf(chapter int) Name {
	return Name{Key: unsettled + strconv.Itoa(chapter), Family: Narrator.Family}
}

func (n Name) isNarrator() bool {
	return n.Family == Narrator.Family && strings.HasPrefix(n.Key, unsettled)
}

var enhancement = regexp.MustCompile(`^\+\d+ `)

// Of returns the Name behind a name of an entity of the given kind.
func Of(name, kind string) Name {
	key := strings.TrimPrefix(textmatch.Normalize(name), "the ")
	switch kind {
	case "skill", "title", "class":
		key = strings.TrimSuffix(key, " "+kind)
	case "item":
		key = enhancement.ReplaceAllString(key, "")
	}
	return Name{Key: key, Family: families[kind]}
}

// Mention is an entity as one chapter lists it.
type Mention struct {
	// ID tells the mention apart from all others in the database.
	ID          int64
	Chapter     int
	Name        string
	Named       bool
	Kind        string
	Description string
	Aliases     []string
	// Quotes are passages of the chapter about the entity.
	Quotes []string
	// Has names the classes, titles, skills and items the chapter links to
	// the entity.
	Has []Name
}

// IsNarrator reports whether the mention is a narrator without a name.
func (m Mention) IsNarrator() bool { return Of(m.Name, m.Kind) == Narrator }

// id returns the Name of the mention, or false for an entity that the
// chapter leaves unnamed: its description means nothing to other chapters.
func (m Mention) id(narrators map[int]Name) (Name, bool) {
	if m.IsNarrator() {
		if id, ok := narrators[m.Chapter]; ok {
			return id, true
		}
		return narratorOf(m.Chapter), true
	}
	return Of(m.Name, m.Kind), m.Named
}

// A Verdict says whether two names belong to the same entity.
type Verdict string

const (
	Same      Verdict = "same"
	Different Verdict = "different"
	Unsure    Verdict = "unsure"
)

// Who made a decision.
const (
	ByPerson = "person"
	ByCode   = "code"
	ByModel  = "model"
)

// Pair is two names in a fixed order.
type Pair struct {
	A Name `json:"a"`
	B Name `json:"b"`
}

// NewPair returns the pair of a and b, whichever comes first.
func NewPair(a, b Name) Pair {
	if compareNames(a, b) > 0 {
		a, b = b, a
	}
	return Pair{a, b}
}

func compareNames(a, b Name) int {
	return cmp.Or(cmp.Compare(a.Key, b.Key), cmp.Compare(a.Family, b.Family))
}

// Decision is what somebody decided about a pair.
type Decision struct {
	Pair
	Verdict Verdict `json:"verdict"`
	// From is the chapter in which the story shows that the names are the
	// same. Before it they are kept apart, so that they do not give the
	// reveal away. It is 0 for two spellings of one name, which reveal
	// nothing.
	From   int    `json:"from,omitempty"`
	Reason string `json:"reason,omitempty"`
	// Seen is the last chapter that the reason draws on.
	Seen int    `json:"seen,omitempty"`
	By   string `json:"by"`
	// Model is the model that decided, if one did.
	Model string `json:"model,omitempty"`
}

// Filing says what kind of thing a name stands for, where the chapters
// disagree: one calls a dragon a monster, and another a character.
type Filing struct {
	Name
	Kind string `json:"kind"`
}

// Book holds the mentions of all chapters and what was decided about them.
type Book struct {
	names     map[Name]*record
	order     []Name
	decisions map[Pair]Decision
	kinds     map[Name]string
	// sortings are what was decided about each name, and factions the names of
	// the factions that somebody is said to belong to, by their key.
	sortings map[Name][]Sorting
	factions map[string]string
}

// record is what the chapters say about one name.
type record struct {
	mentions []Mention
	first    int
	last     int
}

// NewBook collects the mentions and decisions. The narrators say who tells a
// chapter that does not name its narrator.
func NewBook(mentions []Mention, decisions []Decision, narrators map[int]Name) *Book {
	b := &Book{names: map[Name]*record{}, decisions: map[Pair]Decision{}}
	mentions = slices.Clone(mentions)
	slices.SortStableFunc(mentions, func(x, y Mention) int { return cmp.Compare(x.Chapter, y.Chapter) })
	for _, m := range mentions {
		id, ok := m.id(narrators)
		if !ok {
			continue
		}
		r := b.names[id]
		if r == nil {
			r = &record{first: m.Chapter}
			b.names[id] = r
			b.order = append(b.order, id)
		}
		r.mentions = append(r.mentions, m)
		r.last = m.Chapter
	}
	for _, pair := range b.sameSpelling() {
		b.decisions[pair] = Decision{Pair: pair, Verdict: Same, By: ByCode, Reason: "the same but for punctuation or a plural"}
	}
	for _, d := range decisions {
		b.decisions[d.Pair] = d
	}
	return b
}

// File takes the kinds that somebody decided. They count for the whole entity,
// from its first chapter on.
func (b *Book) File(filings []Filing) {
	b.kinds = map[Name]string{}
	for _, f := range filings {
		b.kinds[f.Name] = f.Kind
	}
}

// sameSpelling returns the pairs of names that differ only in punctuation
// or a plural.
func (b *Book) sameSpelling() []Pair {
	type squashed struct{ letters, family string }
	first := map[squashed]Name{}
	var pairs []Pair
	for _, id := range b.order {
		k := squashed{letters(id.Key), id.Family}
		if other, ok := first[k]; ok {
			pairs = append(pairs, NewPair(other, id))
			continue
		}
		first[k] = id
	}
	for _, id := range b.order {
		k := squashed{letters(id.Key), id.Family}
		if other, ok := first[squashed{k.letters + "s", k.family}]; ok && len(k.letters) >= 4 && b.shareKind(id, other) && !b.is(id, "character") {
			pairs = append(pairs, NewPair(id, other))
		}
	}
	return pairs
}

func letters(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return -1
	}, s)
}

func (b *Book) is(id Name, kind string) bool {
	return slices.ContainsFunc(b.names[id].mentions, func(m Mention) bool { return m.Kind == kind })
}

func (b *Book) shareKind(x, y Name) bool {
	return slices.ContainsFunc(b.names[x].mentions, func(m Mention) bool { return b.is(y, m.Kind) })
}

// Find returns the names that a person can mean by s: a name, or a name
// followed by one of its kinds in brackets, as in "Oru (faction)".
func (b *Book) Find(s string) []Name {
	name, kind := s, ""
	if i := strings.LastIndex(s, " ("); i > 0 && strings.HasSuffix(s, ")") {
		if _, ok := families[s[i+2:len(s)-1]]; ok {
			name, kind = s[:i], s[i+2:len(s)-1]
		}
	}
	var found []Name
	for k := range families {
		id := Of(name, k)
		if r := b.names[id]; r != nil && (kind == "" || b.is(id, kind)) && !slices.Contains(found, id) {
			found = append(found, id)
		}
	}
	slices.SortFunc(found, compareNames)
	return found
}

// Kind returns the kind that was decided for the name, and otherwise the one
// that most chapters give it.
func (b *Book) Kind(id Name) string {
	if kind := b.kinds[id]; kind != "" {
		return kind
	}
	return mostCommon(b.names[id].mentions, func(m Mention) string { return m.Kind })
}

// Spelling returns the spelling that most chapters use.
func (b *Book) Spelling(id Name) string {
	return mostCommon(b.names[id].mentions, func(m Mention) string { return m.Name })
}

func mostCommon(mentions []Mention, of func(Mention) string) string {
	count := map[string]int{}
	best := ""
	for _, m := range mentions {
		v := of(m)
		count[v]++
		if count[v] > count[best] {
			best = v
		}
	}
	return best
}

// Unsettled returns the chapters whose narrator nobody has named.
func (b *Book) Unsettled() []int {
	var chapters []int
	for _, id := range b.order {
		if id.isNarrator() {
			chapters = append(chapters, b.names[id].first)
		}
	}
	return chapters
}

// Has reports whether any chapter uses the name.
func (b *Book) Has(id Name) bool { return b.names[id] != nil }

// First returns the first chapter that uses the name.
func (b *Book) First(id Name) int { return b.names[id].first }

// Entity is what the reader knows as one thing.
type Entity struct {
	// Name is the spelling that most chapters use, written as a heading. The
	// description of something without a name stays as it is.
	Name string
	// Kind is the kind that was decided, and otherwise the one that most
	// chapters give it.
	Kind  string
	Names []Name
	// Spellings are all forms the chapters use, the most frequent first.
	Spellings []Spelling
	First     int
	Last      int
	// Chapters counts the chapters that mention it.
	Chapters int
	// Mentions are the IDs of its mentions, in the order of the chapters.
	Mentions []int64
	// Sort is the one of Sorts that was decided, or empty.
	Sort string
	// Races and Member are the races and the factions that were decided, the
	// latter in the order of the chapters.
	Races  []Race
	Member []Sorting
	// Part names what this place or faction belongs to, and Lies what it lies
	// in. They are nil if nothing is said.
	Part, Lies *Sorting
	// Earth is true for a faction outside of the game.
	Earth bool
}

// Spelling is one form of an entity's name.
type Spelling struct {
	Text     string
	First    int
	Chapters int
}

// Conflict is a pair that was decided to be the same although other
// decisions keep their entities apart.
type Conflict struct{ Pair }

// Entities returns the entities as a reader of chapter upto knows them, the
// most mentioned first. Decisions that contradict one that weighs more are
// left out and returned as conflicts.
func (b *Book) Entities(upto int) ([]Entity, []Conflict) {
	knows := func(id Name) bool { return b.names[id] != nil && b.names[id].first <= upto }
	parent := map[Name]Name{}
	members := map[Name][]Name{}
	add := func(id Name) {
		if _, ok := parent[id]; !ok {
			parent[id] = id
			members[id] = []Name{id}
		}
	}
	for _, id := range b.order {
		if knows(id) {
			add(id)
		}
	}
	var joins []Decision
	for _, d := range b.decisions {
		if d.Verdict == Same && d.From <= upto {
			add(d.A)
			add(d.B)
			joins = append(joins, d)
		}
	}
	weight := map[string]int{ByPerson: 0, ByCode: 1, ByModel: 2}
	// A name that no chapter up to upto uses still links two that they do use,
	// and is left out of the entity. These links come last and wait for a
	// reveal that is to come.
	ahead := func(d Decision) int {
		if knows(d.A) && knows(d.B) {
			return 0
		}
		return 1
	}
	slices.SortFunc(joins, func(x, y Decision) int {
		return cmp.Or(cmp.Compare(ahead(x), ahead(y)), cmp.Compare(weight[x.By], weight[y.By]), cmp.Compare(x.From, y.From),
			compareNames(x.A, y.A), compareNames(x.B, y.B))
	})
	var conflicts []Conflict
	for _, d := range joins {
		x, y := parent[d.A], parent[d.B]
		if x == y {
			continue
		}
		if ahead(d) == 0 && b.apart(members[x], members[y]) {
			conflicts = append(conflicts, Conflict{d.Pair})
			continue
		}
		if ahead(d) == 1 && (b.apart(members[x], members[y]) || b.revealed(members[x], members[y]) > upto) {
			continue
		}
		for _, id := range members[y] {
			parent[id] = x
		}
		members[x] = append(members[x], members[y]...)
		delete(members, y)
	}

	var entities []Entity
	for _, group := range members {
		group = slices.DeleteFunc(group, func(id Name) bool { return !knows(id) })
		if len(group) > 0 {
			entities = append(entities, b.entity(group, upto))
		}
	}
	slices.SortFunc(entities, func(x, y Entity) int {
		return cmp.Or(cmp.Compare(y.Chapters, x.Chapters), cmp.Compare(x.First, y.First),
			cmp.Compare(x.Name, y.Name), cmp.Compare(x.Kind, y.Kind))
	})
	return entities, conflicts
}

// apart reports whether any name of xs was decided to differ from any of ys.
func (b *Book) apart(xs, ys []Name) bool {
	for _, x := range xs {
		for _, y := range ys {
			if b.decisions[NewPair(x, y)].Verdict == Different {
				return true
			}
		}
	}
	return false
}

// revealed returns the last chapter from which on a name of xs was decided to
// be one of ys.
func (b *Book) revealed(xs, ys []Name) int {
	last := 0
	for _, x := range xs {
		for _, y := range ys {
			if d := b.decisions[NewPair(x, y)]; d.Verdict == Same {
				last = max(last, d.From)
			}
		}
	}
	return last
}

func (b *Book) entity(group []Name, upto int) Entity {
	slices.SortFunc(group, compareNames)
	e := Entity{Names: group}
	var mentions []Mention
	for _, id := range group {
		for _, m := range b.names[id].mentions {
			if m.Chapter <= upto {
				mentions = append(mentions, m)
			}
		}
	}
	slices.SortStableFunc(mentions, func(x, y Mention) int { return cmp.Compare(x.Chapter, y.Chapter) })

	chapters := map[int]bool{}
	spellings := map[string]map[int]bool{}
	use := func(text string, chapter int) {
		if spellings[text] == nil {
			spellings[text] = map[int]bool{}
		}
		spellings[text][chapter] = true
	}
	var named []Mention
	for _, m := range mentions {
		e.Mentions = append(e.Mentions, m.ID)
		chapters[m.Chapter] = true
		if m.Named {
			named = append(named, m)
			use(m.Name, m.Chapter)
		}
		for _, alias := range m.Aliases {
			if b.label(alias, m) {
				use(alias, m.Chapter)
			}
		}
	}
	if len(named) == 0 {
		named = mentions
	}
	e.Name = commonName(named)
	if named[0].Named {
		e.Name = heading(e.Name)
	}
	e.Kind = mostCommon(named, func(m Mention) string { return m.Kind })
	for _, id := range group {
		if kind := b.kinds[id]; kind != "" {
			e.Kind = kind
			break
		}
	}
	b.sort(&e, upto)
	e.First, e.Last, e.Chapters = mentions[0].Chapter, mentions[len(mentions)-1].Chapter, len(chapters)

	// Spellings that differ only in typography or a label count as one.
	byNorm := map[string]*Spelling{}
	for text, in := range spellings {
		first := upto
		for n := range in {
			first = min(first, n)
		}
		norm := Of(text, e.Kind).Key
		if have := byNorm[norm]; have == nil {
			byNorm[norm] = &Spelling{Text: text, First: first, Chapters: len(in)}
		} else {
			if len(in) > have.Chapters || len(in) == have.Chapters && text < have.Text {
				have.Text = text
			}
			have.First = min(have.First, first)
			have.Chapters = max(have.Chapters, len(in))
		}
	}
	for _, s := range byNorm {
		e.Spellings = append(e.Spellings, *s)
	}
	slices.SortFunc(e.Spellings, func(x, y Spelling) int {
		return cmp.Or(cmp.Compare(y.Chapters, x.Chapters), cmp.Compare(x.First, y.First), cmp.Compare(x.Text, y.Text))
	})
	return e
}

// label reports whether an alias that a chapter states is shown as another
// name of the entity. An alias never joins two entities on its own, because
// chapters also list forms of address, such as "Master", that fit many. One
// that names an entity itself is a question for a decision, and one in lower
// case is a description.
func (b *Book) label(alias string, m Mention) bool {
	if alias == "" || unicode.IsLower([]rune(alias)[0]) {
		return false
	}
	for _, id := range b.Find(alias) {
		if id != Of(m.Name, m.Kind) {
			return false
		}
	}
	return true
}
