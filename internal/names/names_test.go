package names

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func mention(chapter int, name, kind string, aliases ...string) Mention {
	return Mention{Chapter: chapter, Name: name, Named: true, Kind: kind, Aliases: aliases}
}

func decide(verdict Verdict, by string, from int, a, b Name) Decision {
	return Decision{Pair: NewPair(a, b), Verdict: verdict, From: from, By: by}
}

// find returns the entity that uses the spelling, and fails if several do.
func find(t *testing.T, entities []Entity, spelling string) Entity {
	t.Helper()
	var found []Entity
	for _, e := range entities {
		for _, s := range e.Spellings {
			if s.Text == spelling {
				found = append(found, e)
			}
		}
	}
	if len(found) != 1 {
		t.Fatalf("%q belongs to %d entities, want 1: %+v", spelling, len(found), found)
	}
	return found[0]
}

func spellings(e Entity) []string {
	var texts []string
	for _, s := range e.Spellings {
		texts = append(texts, s.Text)
	}
	return texts
}

func TestCodeJoinsOnlySpellings(t *testing.T) {
	b := NewBook([]Mention{
		mention(1, "Smith’s Rest", "place"),
		mention(2, "The Smith's Rest", "place"),
		mention(1, "Ember Strike", "skill"),
		mention(3, "Ember Strike skill", "skill"),
		mention(1, "Ember Hammer", "item"),
		mention(4, "+3 Ember Hammer", "item"),
		mention(5, "Iron Boar", "monster"),
		mention(6, "iron boars", "monster"),
		mention(7, "O.R.U Guild", "faction"),
		mention(8, "O.R.U. Guild", "faction"),
		// A person is not the plural of another.
		mention(5, "Maren", "character"),
		mention(6, "Marens", "character"),
		// Alike, and another thing.
		mention(5, "North Gate", "place"),
		mention(6, "South Gate", "place"),
	}, nil, nil)
	entities, conflicts := b.Entities(100)
	if len(entities) != 9 || len(conflicts) != 0 {
		t.Errorf("got %d entities and %d conflicts, want 9 and 0: %+v", len(entities), len(conflicts), entities)
	}
	if e := find(t, entities, "Ember Strike"); e.Chapters != 2 || len(e.Spellings) != 1 {
		t.Errorf("skill: got %+v, want one spelling in two chapters", e)
	}
}

func TestAnAliasNeverJoinsEntities(t *testing.T) {
	b := NewBook([]Mention{
		mention(1, "Maren", "character", "Captain", "the smith's girl"),
		mention(2, "Old Tobben", "character", "Captain"),
		mention(3, "Maren", "character", "Ember Knight"),
		mention(3, "Ember Knight", "title"),
	}, nil, nil)
	entities, _ := b.Entities(3)
	if len(entities) != 3 {
		t.Fatalf("got %d entities, want 3: %+v", len(entities), entities)
	}
	// A description is no name, and a title is an entity of its own.
	if got, want := spellings(entities[0]), []string{"Maren", "Captain"}; !reflect.DeepEqual(got, want) {
		t.Errorf("spellings: got %q, want %q", got, want)
	}

	// Sharing an alias is worth a question.
	var asked []Pair
	for _, c := range b.Candidates() {
		asked = append(asked, c.Pair)
	}
	if want := []Pair{NewPair(Of("Maren", "character"), Of("Old Tobben", "character"))}; !reflect.DeepEqual(asked, want) {
		t.Errorf("asked %v, want %v", asked, want)
	}
}

func TestARevealCountsFromItsChapter(t *testing.T) {
	nova, maren, mare := Of("Pale Nova", "character"), Of("Maren", "character"), Of("Mareen", "character")
	b := NewBook([]Mention{
		mention(1, "Pale Nova", "character"),
		mention(2, "Maren", "character"),
		mention(5, "Maren", "character"),
		mention(9, "Mareen", "character"),
	}, []Decision{
		decide(Same, ByModel, 40, nova, maren),
		decide(Same, ByModel, 0, maren, mare),
	}, nil)
	for upto, want := range map[int]int{1: 1, 2: 2, 39: 2, 40: 1} {
		if entities, _ := b.Entities(upto); len(entities) != want {
			t.Errorf("chapter %d: got %d entities, want %d", upto, len(entities), want)
		}
	}
	entities, _ := b.Entities(8)
	if e := find(t, entities, "Maren"); e.Last != 5 || len(e.Spellings) != 1 {
		t.Errorf("chapter 8 shows something later: %+v", e)
	}
}

func TestALaterNameLinksEarlierOnes(t *testing.T) {
	mentions := []Mention{
		{ID: 1, Name: "Tide Sect", Kind: "faction", Named: true, Chapter: 1},
		{ID: 2, Name: "Sect of Tides", Kind: "faction", Named: true, Chapter: 2},
		{ID: 3, Name: "Tidal Sect", Kind: "faction", Named: true, Chapter: 9},
	}
	tide, tides, tidal := Of("Tide Sect", "faction"), Of("Sect of Tides", "faction"), Of("Tidal Sect", "faction")
	same := func(a, b Name, from int) Decision {
		return Decision{Pair: NewPair(a, b), Verdict: Same, From: from, By: ByModel}
	}
	links := []Decision{same(tide, tidal, 0), same(tides, tidal, 0)}
	for name, tt := range map[string]struct {
		decisions []Decision
		want      int
	}{
		"the later name links both":   {links, 1},
		"a reveal is still to come":   {append(slices.Clone(links), same(tide, tides, 6)), 2},
		"they were decided to differ": {append(slices.Clone(links), Decision{Pair: NewPair(tide, tides), Verdict: Different, By: ByModel}), 2},
		"one link counts later":       {[]Decision{same(tide, tidal, 0), same(tides, tidal, 9)}, 2},
	} {
		// What chapter 2 shows does not depend on whether chapter 9 was read.
		for _, read := range [][]Mention{mentions[:2], mentions} {
			entities, conflicts := NewBook(read, tt.decisions, nil).Entities(2)
			if len(entities) != tt.want || len(conflicts) != 0 {
				t.Errorf("%s: got %d entities and %d conflicts, want %d and none", name, len(entities), len(conflicts), tt.want)
			}
			for _, e := range entities {
				if slices.Contains(e.Names, tidal) {
					t.Errorf("%s: the entity holds a name of a later chapter", name)
				}
			}
		}
	}
}

func TestDecisionsThatContradictEachOther(t *testing.T) {
	a, b2, c := Of("Maren", "character"), Of("Mare", "character"), Of("Marel", "character")
	mentions := []Mention{mention(1, "Maren", "character"), mention(1, "Mare", "character"), mention(1, "Marel", "character")}

	b := NewBook(mentions, []Decision{
		decide(Same, ByModel, 0, a, b2),
		decide(Same, ByPerson, 0, b2, c),
		decide(Different, ByModel, 0, a, c),
	}, nil)
	entities, conflicts := b.Entities(1)
	if len(entities) != 2 || len(conflicts) != 1 || conflicts[0].Pair != NewPair(a, b2) {
		t.Errorf("got %d entities and conflicts %v, want the person's pair joined and the model's left out", len(entities), conflicts)
	}
}

func TestTheNarrator(t *testing.T) {
	narrator := func(chapter int) Mention {
		return Mention{Chapter: chapter, Name: "the narrator", Kind: "character", Has: []Name{Of("Ember Hammer", "item"), Of("Ember Strike", "skill")}}
	}
	mentions := []Mention{
		narrator(1),
		{Chapter: 1, Name: "the narrator's boots", Kind: "item"},
		mention(2, "Maren", "character"),
		narrator(3),
		narrator(7),
	}
	maren := Of("Maren", "character")
	b := NewBook(mentions, nil, map[int]Name{1: maren, 3: maren})
	entities, _ := b.Entities(7)
	if len(entities) != 2 || entities[0].Name != "Maren" || entities[0].Chapters != 3 || len(entities[0].Spellings) != 1 {
		t.Errorf("got %+v, want Maren in three chapters and the narrator of chapter 7", entities)
	}
	if entities[1].Name != "the narrator" || entities[1].First != 7 {
		t.Errorf("got %+v, want the narrator of chapter 7", entities[1])
	}
	if got := b.Unsettled(); !reflect.DeepEqual(got, []int{7}) {
		t.Errorf("unsettled: got %v, want chapter 7", got)
	}
	// Before the chapter that gives the name, the reader sees the narrator.
	if entities, _ := b.Entities(1); len(entities) != 1 || entities[0].Name != "the narrator" {
		t.Errorf("chapter 1: got %+v", entities)
	}

	// Without word on who they are, narrators are not one person, and that
	// is not a question about names.
	b = NewBook(mentions, nil, nil)
	if entities, _ := b.Entities(7); len(entities) != 4 {
		t.Errorf("got %d entities, want Maren and three narrators", len(entities))
	}
	if c := b.Candidates(); len(c) != 0 {
		t.Errorf("asks about %v", c)
	}
}

func TestCandidates(t *testing.T) {
	hammer, strike := Of("Ember Hammer", "item"), Of("Ember Strike", "skill")
	owner := func(m Mention) Mention { m.Has = []Name{hammer, strike}; return m }
	b := NewBook([]Mention{
		mention(1, "Tobben", "character"),
		mention(1, "Tobbne", "character"),
		mention(2, "Lord Tobben", "character"),
		mention(2, "Oru", "character"),
		mention(2, "Oru", "faction"),
		mention(2, "Oru's Temple", "place"),
		mention(2, "smith", "class"),
		mention(2, "master smith", "class"),
		owner(mention(3, "Sela", "character")),
		owner(mention(9, "Zaira", "character")),
	}, []Decision{decide(Different, ByModel, 0, Of("Tobbne", "character"), Of("Lord Tobben", "character"))}, nil)

	got := map[Pair]string{}
	for _, c := range b.Candidates() {
		got[c.Pair] = strings.Join(c.Why, "; ")
		if want := c.Pair == NewPair(Of("Tobben", "character"), Of("Tobbne", "character")); want != (len(c.Together) == 1) && c.A.Key != "oru" {
			t.Errorf("%v: listed together in %v", c.Pair, c.Together)
		}
	}
	want := map[Pair]string{
		NewPair(Of("Tobben", "character"), Of("Tobbne", "character")):      "spelled alike",
		NewPair(Of("Tobben", "character"), Of("Lord Tobben", "character")): "one name contains the other",
		NewPair(Of("Oru", "character"), Of("Oru", "faction")):              "the same name for things of a different kind",
		NewPair(Of("Sela", "character"), Of("Zaira", "character")):         "one appears after the other is gone, with 2 of the same skills, items or titles",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("candidates:\n got %v\nwant %v", got, want)
	}
}

func TestDistance(t *testing.T) {
	for _, tt := range []struct {
		x, y string
		want int
	}{{"maren", "maren", 0}, {"maren", "mraen", 1}, {"maren", "mare", 1}, {"maren", "moran", 2}, {"", "abc", 3}} {
		if got := distance([]rune(tt.x), []rune(tt.y)); got != tt.want {
			t.Errorf("distance(%q, %q): got %d, want %d", tt.x, tt.y, got, tt.want)
		}
	}
}

func TestQuestionsKeepRelatedPairsTogether(t *testing.T) {
	var mentions []Mention
	for i, name := range []string{"Tobben", "Sir Tobben", "Lord Tobben", "Captain Tobben", "Sela", "Lady Sela"} {
		mentions = append(mentions, mention(i+1, name, "character"))
	}
	b := NewBook(mentions, nil, nil)
	questions := b.Questions(b.Candidates())
	if len(questions) != 1 || len(questions[0].Pairs) != 4 {
		t.Fatalf("got %+v, want 4 pairs in one request", questions)
	}
	if n := strings.Count(questions[0].Text, `"Tobben" (character)`); n != 1 {
		t.Errorf("the notes on a name stand in the request %d times, want once", n)
	}
}

func TestAnswered(t *testing.T) {
	b := NewBook([]Mention{
		mention(2, "Tobben", "character"), mention(7, "Tobben", "character"),
		mention(5, "Lord Tobben", "character"), mention(3, "Captain Tobben", "character"), mention(4, "Tobbne", "character"),
	}, nil, nil)
	questions := b.Questions(b.Candidates())
	if len(questions) != 1 {
		t.Fatalf("got %d requests, want 1", len(questions))
	}
	q := questions[0]

	// The pairs come in alphabetical order: captain/tobben,
	// lord/tobben, tobben/tobbne.
	got, err := b.Answered(q, Answers{[]Answer{
		{Pair: 3, Verdict: "same", How: "spelling"},
		// Chapter 1 cannot reveal a name that chapter 5 uses first.
		{Pair: 2, Verdict: "same", How: "identity", Chapter: 1},
		{Pair: 1, Verdict: "same", How: "identity"},
	}}, "a-model")
	if err != nil {
		t.Fatal(err)
	}
	var from []int
	for _, d := range got {
		from = append(from, d.From)
		if d.By != ByModel || d.Model != "a-model" || d.Verdict != Same || d.Seen != 7 {
			t.Errorf("decision: got %+v", d)
		}
	}
	if want := []int{7, 5, 0}; !reflect.DeepEqual(from, want) {
		t.Errorf("the names are one from chapters %v on, want %v", from, want)
	}

	for name, bad := range map[string][]Answer{
		"left out": {{Pair: 1, Verdict: "same"}},
		"twice":    {{Pair: 1, Verdict: "same"}, {Pair: 1, Verdict: "different"}, {Pair: 2, Verdict: "same"}},
		"unknown":  {{Pair: 1, Verdict: "same"}, {Pair: 2, Verdict: "same"}, {Pair: 4, Verdict: "same"}},
	} {
		if _, err := b.Answered(q, Answers{bad}, "a-model"); err == nil {
			t.Errorf("a pair %s: got no error", name)
		}
	}
}

func TestContains(t *testing.T) {
	for _, tt := range []struct {
		long, short string
		want        bool
	}{
		{"lord tobben", "tobben", true},
		{"northern salt cave", "north salt cave", true},
		{"ironvale castle's cellar", "ironvale cellar", true},
		{"tobben's hammer", "tobben", false},
		{"salt cave", "cave salt", false},
		{"northern", "north", false},
	} {
		if got := contains(tt.long, tt.short); got != tt.want {
			t.Errorf("contains(%q, %q): got %v, want %v", tt.long, tt.short, got, tt.want)
		}
	}
}

func TestHeading(t *testing.T) {
	for name, want := range map[string]string{
		"ember hammer":          "Ember Hammer",
		"the smith’s hammer":    "The Smith's Hammer",
		"King of the ash":       "King of the Ash",
		"2nd keeper":            "2nd Keeper",
		"flash (faint)":         "Flash (Faint)",
		"half-orc":              "Half-orc",
		"Maren von Steinfelder": "Maren von Steinfelder",
	} {
		if got := heading(name); got != want {
			t.Errorf("%q: got %q, want %q", name, got, want)
		}
	}
}

func TestEntityIsShownInOneWay(t *testing.T) {
	b := NewBook([]Mention{
		{ID: 1, Chapter: 1, Name: "Old Ash", Named: true, Kind: "monster"},
		{ID: 2, Chapter: 2, Name: "ash drake", Named: true, Kind: "monster"},
		{ID: 3, Chapter: 3, Name: "Ash Drake", Named: true, Kind: "character"},
		{ID: 4, Chapter: 4, Name: "Ash drake", Named: true, Kind: "monster"},
	}, nil, nil)
	drake := Of("Ash Drake", "monster")
	b.File([]Filing{{Name: drake, Kind: "character"}})
	entities, _ := b.Entities(4)
	if len(entities) != 2 || entities[0].Name != "Ash Drake" || entities[0].Kind != "character" || entities[1].Kind != "monster" {
		t.Errorf("got %+v", entities)
	}
	if b.Kind(drake) != "character" {
		t.Errorf("got the kind %s", b.Kind(drake))
	}
}
