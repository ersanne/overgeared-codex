package eval

import (
	"strings"
	"testing"

	"overgeared-codex/internal/novel"
	"overgeared-codex/internal/textmatch"
)

const chapter = `Maren opened her status window.

Name: Maren
Level: 14 (20/300)
Strength: 12 Stamina: 9

"Still a Novice Smith," Old Tobben said. People called the old man Tobben the Anvil, or just Anvil.

[Your level has risen by 2.]

Maren equipped the Ember Hammer. Attack power: 40~55. Her strength rose by 10.

The Iron Boar charged out of the old furnace, and Maren struck it down.`

func entity(name, kind string, aliases ...string) novel.CheckedEntity {
	return novel.CheckedEntity{Entity: novel.Entity{Name: name, Named: true, Kind: kind, Aliases: aliases}}
}

func event(kind, subject, object, time, evidence string, values ...novel.Value) novel.CheckedEvent {
	return novel.CheckedEvent{Event: novel.Event{
		Type: kind, Subject: subject, Object: object, Time: time, Evidence: evidence, Values: values,
	}}
}

func value(attribute, v, kind string) novel.Value {
	return novel.Value{Attribute: attribute, Value: v, Kind: kind}
}

// thorough is a run that reports the chapter in full.
func thorough() novel.Extraction {
	return novel.Extraction{
		Entities: []novel.CheckedEntity{
			entity("Maren", "character"),
			entity("Old Tobben", "character", "Tobben the Anvil"),
			entity("Novice Smith", "class"),
			entity("Ember Hammer", "item"),
			entity("Iron Boar", "monster"),
			{Entity: novel.Entity{Name: "the old furnace", Kind: "place"}},
		},
		Events: []novel.CheckedEvent{
			event("stat", "Maren", "", "now", "Level: 14 (20/300) Strength: 12 Stamina: 9",
				value("level", "14", "absolute"), value("strength", "12", "absolute"), value("stamina", "9", "absolute")),
			event("class", "Maren", "Novice Smith", "now", `"Still a Novice Smith," Old Tobben said.`),
			event("stat", "Maren", "", "now", "[Your level has risen by 2.]", value("level", "+2", "delta")),
			event("item", "Ember Hammer", "", "now", "Attack power: 40~55.", value("attack power", "40~55", "absolute")),
			event("stat", "Maren", "", "now", "Her strength rose by 10.", value("strength", "+10", "delta")),
			event("combat", "Maren", "Iron Boar", "now", "Maren struck it down.", value("outcome", "won", "absolute")),
			event("stat", "the old furnace", "", "now", "the old furnace", value("heat", "high", "absolute")),
		},
	}
}

// sloppy is a run that words things differently, misses the hammer, gives
// the stamina the wrong label, invents a level and quotes a sentence that
// the chapter does not hold.
func sloppy() novel.Extraction {
	return novel.Extraction{
		Entities: []novel.CheckedEntity{
			entity("Maren", "character"),
			entity("Tobben the Anvil", "character", "Old Tobben", "Anvil"),
			entity("Iron Boar", "monster"),
			entity("Novice Smith", "class"),
			entity("Grand Forge", "place"),
		},
		Events: []novel.CheckedEvent{
			event("stat", "Maren", "", "now", "Level: 14 (20/300)\nStrength: 12 Stamina: 9",
				value("Lv", "14", "absolute"), value("strength stat", "12", "absolute"), value("strength", "9", "absolute")),
			event("stat", "Maren", "", "now", "Your level has risen by 2", value("level up", "2", "delta")),
			event("stat", "Maren", "", "now", "Her strength rose by 10.", value("level", "30", "absolute")),
			event("combat", "Iron Boar", "Maren", "now", "The Iron Boar charged out of the old furnace", value("Outcome", "lost", "absolute")),
			event("class", "Tobben the Anvil", "Novice Smith", "now", `"Still a Novice Smith," Old Tobben said.`),
			event("stat", "Maren", "", "now", "Maren reached level 40 before the winter ended.", value("level", "40", "absolute")),
		},
	}
}

func claims(t *testing.T, x novel.Extraction) ([]Claim, textmatch.Text) {
	t.Helper()
	text := textmatch.NewText(chapter)
	c, _ := Claims(x, text)
	return c, text
}

// judged returns an answer key in which every claim of the thorough run is
// right and the two things the sloppy run made up are wrong.
func judged(t *testing.T) (*Gold, textmatch.Text) {
	t.Helper()
	right, text := claims(t, thorough())
	g := &Gold{Chapter: 1, TextID: textID(text)}
	for _, c := range right {
		g.Set(c.Item, Right, "")
	}
	other, _ := claims(t, sloppy())
	for _, c := range other {
		switch {
		case c.Kind == Value && c.Value == "30", c.Kind == Link && c.Type == "class" && c.Subject != "Maren":
			g.Set(c.Item, Wrong, "")
		case c.Kind == Value && c.Value == "9":
			g.SetAttribute(c.Item, c.Attribute, true)
		}
	}
	return g, text
}

func TestClaimsLocateValues(t *testing.T) {
	got, text := claims(t, thorough())
	want := map[string]string{ // attribute and value -> the chapter from the value on
		"level 14":           "14 (20/300)",
		"strength 12":        "12 stamina",
		"stamina 9":          "9 \"still",
		"level +2":           "2.] maren",
		"attack power 40~55": "40~55. her",
		"strength +10":       "10. the iron",
	}
	values := 0
	for _, c := range got {
		if c.Kind != Value {
			continue
		}
		values++
		span, ok := c.Span()
		if !ok {
			t.Errorf("%s %s: not found in the chapter", c.Attribute, c.Value)
			continue
		}
		rest := text.Norm[span.Start:]
		if w := want[c.Attribute+" "+c.Value]; !strings.HasPrefix(rest, w) {
			t.Errorf("%s %s: found at %q, want at %q", c.Attribute, c.Value, rest[:min(len(rest), 20)], w)
		}
	}
	if values != len(want) {
		t.Errorf("got %d values, want %d", values, len(want))
	}
}

func TestLocateValueNextToItsLabel(t *testing.T) {
	text := textmatch.NewText("She was 16th in the guild and had lost two levels, though she was above level 70. " +
		"Ember Hammer. Durability: 30/90 Weight: 90. Needs: Level 9 or higher, more than 90 strength. Strength: 1 Stamina: 1")
	quote := []textmatch.Span{{Start: 0, End: len(text.Norm)}}
	tests := []struct {
		attribute, value, want string // want: the text from the value on
	}{
		{"durability", "30/90", "30/90 weight"},
		{"weight", "90", "90. needs"},
		{"required strength", "90", "90 strength"},
		{"needed level", "9", "9 or higher"},
		{"strength", "1", "1 stamina"},
		{"stamina", "1", "1"},
		{"Stamina stat", "1", "1"},
		{"sharpness", "90", "90 weight"}, // no label to go by: the first one
		{"guild rank", "16", "16th in"},
		{"guild rank", "16th", "16th in"},
		{"level", "-2", "two levels"},
		{"level", "over 70", "70. ember"},
	}
	for _, tt := range tests {
		span, ok := locateValue(text, quote, tt.attribute, tt.value)
		// A lone "1" must be the last one of the text.
		rest := text.Norm[span.Start:]
		if !ok || rest != tt.want && (len(tt.want) == 1 || !strings.HasPrefix(rest, tt.want)) {
			t.Errorf("%s %s: found at %q, want at %q", tt.attribute, tt.value, rest, tt.want)
		}
	}
	if _, ok := locateValue(text, quote, "weight", "9000"); ok {
		t.Error("found a value that the quote does not hold")
	}
}

func TestClaimsLeaveOutWhatCannotBeMatched(t *testing.T) {
	text := textmatch.NewText(chapter)
	got, unscored := Claims(thorough(), text)
	if unscored != 1 {
		t.Errorf("unscored = %d, want 1 for the value of the unnamed furnace", unscored)
	}
	for _, c := range got {
		if strings.Contains(c.Subject, "furnace") {
			t.Errorf("claim about an unnamed entity: %+v", c.Item)
		}
		if c.Kind == Value && c.Attribute == "outcome" {
			t.Errorf("the outcome of a fight is a value: %+v", c.Item)
		}
		if c.Kind == Link && c.Type == "combat" && c.Value != "won" {
			t.Errorf("combat link has outcome %q, want won", c.Value)
		}
	}
}

func TestPoolMergesWordings(t *testing.T) {
	a, text := claims(t, thorough())
	b, _ := claims(t, sloppy())
	g := &Gold{Chapter: 1, TextID: textID(text)}
	pool := g.Pool([]Run{{Name: "a", Claims: a}, {Name: "b", Claims: b}}, text)

	both := map[string]bool{}
	for _, c := range pool {
		if len(c.Runs) == 2 {
			both[c.Kind+" "+c.Subject+" "+c.Object+c.Value] = true
		}
	}
	for _, want := range []string{
		"value Maren 14",          // "level" and "Lv"
		"value Maren 12",          // "strength" and "strength stat"
		"value Maren 9",           // right place, though one run mislabels it
		"value Maren +2",          // "+2" and "2"
		"link Maren Iron Boarwon", // "Maren won" and "Iron Boar lost"
		"name Tobben the Anvil ",  // a name in one run, an alias in the other
		"alias Old Tobben Tobben the Anvil",
	} {
		if !both[want] {
			t.Errorf("the runs do not share %q; shared: %v", want, both)
		}
	}

	for _, c := range pool {
		if c.Value == "40" {
			t.Errorf("a claim with a quote from outside the chapter is up for review: %+v", c.Item)
		}
	}

	// The candidates follow the chapter.
	last := -1
	for _, c := range pool {
		if c.at < last {
			t.Fatalf("candidate %+v comes before its predecessor", c.Item)
		}
		last = c.at
	}
}

func TestScore(t *testing.T) {
	g, text := judged(t)
	a, _ := claims(t, thorough())
	b, _ := claims(t, sloppy())

	tests := []struct {
		name   string
		claims []Claim
		want   Score
	}{
		{"thorough", a, Score{
			Value: {Right: 6, Needed: 6},
			Link:  {Right: 2, Needed: 2},
			Name:  {Right: 6, Needed: 6},
			Alias: {Right: 1, Needed: 1},
		}},
		{"sloppy", b, Score{
			// Right: 14, 12 and +2. Wrong: the invented 30, the mislabeled
			// 9 and the 40 with a quote from nowhere. Missed: the 9, the
			// hammer's 40~55 and +10.
			Value: {Right: 3, Wrong: 3, Needed: 6, Missed: 3},
			// The fight is right, the class of the wrong character is not.
			Link: {Right: 1, Wrong: 1, Needed: 2, Missed: 1},
			// "Anvil" is in the chapter, so it is right without a
			// judgment. "Grand Forge" is not, so it is wrong without one.
			Name: {Right: 6, Wrong: 1, Needed: 6, Missed: 1},
			// "Anvil" is not yet in the answer key as an alias.
			Alias: {Right: 1, Unjudged: 1, Needed: 1},
		}},
	}
	for _, tt := range tests {
		got := g.Score(tt.claims, text)
		for _, kind := range Kinds {
			if got[kind] != tt.want[kind] {
				t.Errorf("%s, %s: got %+v, want %+v", tt.name, kind, got[kind], tt.want[kind])
			}
		}
	}
}

func TestAliasesCountAsLinksOfAnEntity(t *testing.T) {
	text := textmatch.NewText(chapter)
	g := &Gold{Chapter: 1, TextID: textID(text)}
	g.Set(Item{Kind: Alias, Subject: "Old Tobben", Object: "Tobben the Anvil"}, Right, "")
	g.Set(Item{Kind: Alias, Subject: "Tobben the Anvil", Object: "Anvil"}, Right, "")
	g.Set(Item{Kind: Alias, Subject: "Maren", Object: "the narrator"}, Right, "added")

	alias := func(a, b string) Claim { return Claim{Item: Item{Kind: Alias, Subject: a, Object: b}} }
	tests := []struct {
		name   string
		claims []Claim
		want   Count
	}{
		{"none", nil, Count{Needed: 2, Missed: 2}},
		{"a pair the reviewer did not state", []Claim{alias("Anvil", "Old Tobben")}, Count{Right: 1, Needed: 2, Missed: 1}},
		{"all three pairs", []Claim{alias("Anvil", "Old Tobben"), alias("old tobben", "Tobben the Anvil"), alias("Anvil", "Tobben the Anvil")},
			Count{Right: 2, Needed: 2}},
		{"a wrong pair", []Claim{alias("Maren", "Anvil")}, Count{Unjudged: 1, Needed: 2, Missed: 2}},
	}
	for _, tt := range tests {
		if got := g.Score(tt.claims, text)[Alias]; got != tt.want {
			t.Errorf("%s: got %+v, want %+v", tt.name, got, tt.want)
		}
	}

	// Values of the narrator and of the name tied to them are one claim.
	g.Set(Item{Kind: Value, Subject: "the narrator", Attribute: "level", Value: "14", Change: "absolute", Time: "now", At: 40, Len: 2}, Right, "")
	if v := g.Verdict(Item{Kind: Value, Subject: "Maren", Attribute: "Lv", Value: "14", Change: "absolute", Time: "now", At: 40, Len: 2}); v != Right {
		t.Errorf("verdict on the value under the other name = %q, want right", v)
	}
}

func TestGoldFile(t *testing.T) {
	g, text := judged(t)
	dir := t.TempDir()
	if err := g.Save(dir); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(dir, 1, text)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := claims(t, sloppy())
	if got, want := loaded.Score(a, text), g.Score(a, text); got[Value] != want[Value] || got[Link] != want[Link] {
		t.Errorf("the loaded key scores %+v, the saved one %+v", got, want)
	}

	if empty, err := Load(dir, 2, text); err != nil || len(empty.Judgments) != 0 {
		t.Errorf("a chapter without a file: %v, %+v", err, empty)
	}
	if _, err := Load(dir, 1, textmatch.NewText(chapter+" More.")); err == nil {
		t.Error("no error for an answer key made from another text")
	}

	// Clearing a verdict removes the judgment.
	before := len(loaded.Judgments)
	loaded.Set(loaded.Judgments[0].Item, "", "")
	if len(loaded.Judgments) != before-1 {
		t.Errorf("clearing left %d judgments, want %d", len(loaded.Judgments), before-1)
	}
}

// short is a run that quotes the sentence before the one that holds its
// value.
func short() novel.Extraction {
	return novel.Extraction{
		Entities: []novel.CheckedEntity{entity("Maren", "character")},
		Events: []novel.CheckedEvent{
			event("stat", "Maren", "", "now", "Maren equipped the Ember Hammer.", value("Strength", "+10", "delta")),
		},
	}
}

func TestValueOutsideItsQuoteJoinsTheSameValue(t *testing.T) {
	a, text := claims(t, thorough())
	b, _ := claims(t, short())
	runs := []Run{{Name: "short", Claims: b}, {Name: "thorough", Claims: a}}
	if got := runs[0].Unplaced(); got != 1 {
		t.Errorf("the short run has %d values outside their quote, want 1", got)
	}

	find := func(pool []Candidate) []Candidate {
		var found []Candidate
		for _, c := range pool {
			if c.Kind == Value && c.Value == "+10" {
				found = append(found, c)
			}
		}
		return found
	}

	// Without a judgment, the value joins the one that another run placed.
	g := &Gold{Chapter: 1, TextID: textID(text)}
	found := find(g.Pool(runs, text))
	if len(found) != 1 || len(found[0].Runs) != 2 || found[0].Len == 0 {
		t.Fatalf("pool holds %+v, want one placed value that both runs made", found)
	}
	if got := g.Score(b, text)[Value]; got.Unjudged != 1 {
		t.Errorf("before the judgment: %+v, want one unjudged value", got)
	}

	// The judgment on the placed value covers it.
	g.Set(found[0].Item, Right, "")
	if got := g.Score(b, text)[Value]; got.Right != 1 || got.Needed != 1 || got.Missed != 0 {
		t.Errorf("after the judgment: %+v, want one right value and none missed", got)
	}
	g.SetAttribute(found[0].Item, "strength", true)
	if got := g.Score(b, text)[Value]; got.Wrong != 1 {
		t.Errorf("with the attribute marked wrong: %+v, want one wrong value", got)
	}

	// A second value with the same wording leaves it on its own.
	g = &Gold{Chapter: 1, TextID: textID(text)}
	twice := found[0].Item
	twice.At = strings.Index(text.Norm, "12 stamina")
	g.Set(found[0].Item, Right, "")
	g.Set(twice, Right, "")
	if found = find(g.Pool(runs, text)); len(found) != 3 {
		t.Errorf("pool holds %d values, want the two placed ones and the one without a place", len(found))
	}
}

func TestJudgmentOnAValueOutsideItsQuoteGivesWay(t *testing.T) {
	a, text := claims(t, thorough())
	b, _ := claims(t, short())
	var placed, unplaced Item
	for _, c := range append(a, b...) {
		switch {
		case c.Kind == Value && c.Value == "+10" && c.Len > 0:
			placed = c.Item
		case c.Kind == Value && c.Value == "+10":
			unplaced = c.Item
		}
	}

	// Judged on its own, it stays a candidate of its own.
	g := &Gold{Chapter: 1, TextID: textID(text)}
	g.Set(unplaced, Wrong, "")
	values := 0
	for _, c := range g.Pool([]Run{{Name: "short", Claims: b}, {Name: "thorough", Claims: a}}, text) {
		if c.Kind == Value && c.Value == "+10" {
			values++
		}
	}
	if values != 2 {
		t.Errorf("pool holds %d candidates for the value, want 2", values)
	}

	// The judgment on the placed value replaces it.
	g.Set(placed, Right, "")
	if len(g.Judgments) != 1 || g.Judgments[0].Len == 0 {
		t.Fatalf("judgments: %+v, want only the placed value", g.Judgments)
	}
	if got := g.Verdict(unplaced); got != Right {
		t.Errorf("verdict on the value outside its quote: %q, want right", got)
	}

	// An answer key written before the placed value was judged is tidied
	// when it is read.
	g.Judgments = append(g.Judgments, Judgment{Item: unplaced, Verdict: Wrong})
	dir := t.TempDir()
	if err := g.Save(dir); err != nil {
		t.Fatal(err)
	}
	read, err := Load(dir, 1, text)
	if err != nil {
		t.Fatal(err)
	}
	if len(read.Judgments) != 1 {
		t.Errorf("read %d judgments, want 1", len(read.Judgments))
	}
}

func TestModelVerdicts(t *testing.T) {
	a, text := claims(t, thorough())
	var level, strength, class Item
	for _, c := range a {
		switch {
		case c.Kind == Value && c.Value == "14":
			level = c.Item
		case c.Kind == Value && c.Value == "12":
			strength = c.Item
		case c.Kind == Link && c.Type == "class":
			class = c.Item
		}
	}
	g := &Gold{Chapter: 1, TextID: textID(text)}
	g.JudgeNames(a, text)
	g.Set(level, Wrong, ByPerson)

	done, err := g.Apply("judge-1", []Suggestion{
		{Item: level, Verdict: Right},
		{Item: strength, Verdict: Wrong, Note: "belongs to the hammer"},
		{Item: class, Verdict: Unsure, Note: "the text does not say whose class"},
		{Item: Item{Kind: Name, Subject: "Iron Boar"}, Verdict: Wrong, Note: "a kind of animal, not a name"},
		{Item: Item{Kind: Name, Subject: "Maren"}, Verdict: Right},
		{Item: Item{Kind: Value, Subject: "Maren", Attribute: "level", Value: "20/300", Change: "absolute", Time: "now"},
			Verdict: Right, Missed: true, Quote: "Level: 14 (20/300)"},
		{Item: Item{Kind: Alias, Subject: "Old Tobben", Object: "Anvil"}, Verdict: Right, Missed: true},
		// Not missed: the model has just judged it.
		{Item: strength, Verdict: Right, Missed: true},
	}, text)
	if err != nil {
		t.Fatal(err)
	}
	if want := (Applied{Wrong: 2, Unsure: 1, Proposed: 2, Kept: 3}); done != want {
		t.Errorf("applied %+v, want %+v", done, want)
	}

	// A person's verdict stays, and the key remembers what the model said.
	if j, _ := g.Judgment(level); j.Verdict != Wrong || j.Source != ByPerson || j.Model != Right {
		t.Errorf("the value a person judged: %+v", j)
	}
	// The model's verdict counts until a person decides.
	if j, _ := g.Judgment(strength); j.Verdict != Wrong || j.Source != ByModel || !j.Pending() {
		t.Errorf("the value the model judged: %+v", j)
	}
	if got := g.Verdict(strength); got != Wrong {
		t.Errorf("verdict on the value the model judged: %q", got)
	}
	// What the model left open has no verdict.
	if j, _ := g.Judgment(class); j.Verdict != "" || j.Model != Unsure || !j.Pending() || g.Verdict(class) != "" {
		t.Errorf("the link the model was unsure about: %+v", j)
	}
	// A name that the chapter holds gives way only to "names nothing".
	if j, _ := g.Judgment(Item{Kind: Name, Subject: "Iron Boar"}); j.Verdict != Wrong || j.Source != ByModel {
		t.Errorf("the name the model rejected: %+v", j)
	}
	if j, _ := g.Judgment(Item{Kind: Name, Subject: "Maren"}); j.Source != ByCode {
		t.Errorf("the name the model accepted: %+v", j)
	}

	// A missed value gets its place from the quote, and counts for
	// nothing until a person agrees.
	var missed Judgment
	for _, j := range g.Judgments {
		if j.Source == Proposed && j.Kind == Value {
			missed = j
		}
	}
	if span, ok := missed.Span(); !ok || !strings.HasPrefix(text.Norm[span.Start:], "20/300") || missed.Verdict != "" {
		t.Fatalf("the missed value: %+v", missed)
	}
	if got := g.Score(a, text)[Value]; got.Needed != 0 || got.Wrong != 2 {
		t.Errorf("score with the proposal open: %+v, want nothing needed and two wrong", got)
	}
	if len(g.entities()) != 0 {
		t.Error("a proposed alias ties names together before a person agreed")
	}
	g.Set(missed.Item, Right, Added)
	if got := g.Score(a, text)[Value]; got.Needed != 1 || got.Missed != 1 {
		t.Errorf("score with the proposal confirmed: %+v, want one needed and missed", got)
	}

	g.Set(strength, Right, ByPerson)
	want := Tally{Right: 7, Wrong: 2, Person: 3, Model: 1, Code: 5, Waiting: 2, Checked: 3, Overruled: 2}
	if got := g.Tally(); got != want {
		t.Errorf("tally %+v, want %+v", got, want)
	}

	// Applying the file again changes nothing that a person decided.
	if _, err := g.Apply("judge-1", []Suggestion{{Item: strength, Verdict: Wrong}}, text); err != nil {
		t.Fatal(err)
	}
	if j, _ := g.Judgment(strength); j.Verdict != Right || j.Source != ByPerson {
		t.Errorf("after applying again: %+v", j)
	}
}

func TestApplyRefusesWhatDoesNotFit(t *testing.T) {
	text := textmatch.NewText(chapter)
	value := Item{Kind: Value, Subject: "Maren", Attribute: "level", Value: "99", Change: "absolute", Time: "now"}
	for name, s := range map[string]Suggestion{
		"an unknown verdict":             {Item: Item{Kind: Name, Subject: "Maren"}, Verdict: "maybe"},
		"a missed value not in a quote":  {Item: value, Verdict: Right, Missed: true, Quote: "Level: 14 (20/300)"},
		"a missed name not in the text":  {Item: Item{Kind: Name, Subject: "Grand Forge"}, Verdict: Right, Missed: true},
		"a missed item held to be wrong": {Item: Item{Kind: Name, Subject: "Maren"}, Verdict: Wrong, Missed: true},
		"a link without a time":          {Item: Item{Kind: Link, Type: "class", Subject: "Maren", Object: "Novice Smith"}, Verdict: Right},
		"a place outside the chapter":    {Item: Item{Kind: Value, Subject: "Maren", Attribute: "level", Value: "1", Change: "absolute", Time: "now", At: len(chapter), Len: 5}, Verdict: Right},
	} {
		g := &Gold{Chapter: 1, TextID: textID(text)}
		good := Suggestion{Item: Item{Kind: Name, Subject: "Maren"}, Verdict: Wrong}
		if _, err := g.Apply("judge-1", []Suggestion{good, s}, text); err == nil {
			t.Errorf("%s: applied", name)
		} else if strings.Contains(err.Error(), "Maren") || strings.Contains(err.Error(), "Grand Forge") {
			t.Errorf("%s: the error names what the chapter holds: %v", name, err)
		}
		if len(g.Judgments) != 0 {
			t.Errorf("%s: the key changed", name)
		}
	}
}

func TestClaimsSkipAnAliasThatRepeatsTheName(t *testing.T) {
	text := textmatch.NewText("Maren\u2019s Forge stood open.")
	x := novel.Extraction{Entities: []novel.CheckedEntity{entity("Maren\u2019s Forge", "place", "Maren's Forge", "the Forge")}}
	got, _ := Claims(x, text)
	aliases := 0
	for _, c := range got {
		if c.Kind == Alias {
			aliases++
		}
	}
	if aliases != 1 {
		t.Errorf("%d aliases, want only the one that is another name", aliases)
	}
}

func TestTwoRightReadingsOfOnePlaceAreOneFact(t *testing.T) {
	a, text := claims(t, thorough())
	var change Item
	for _, c := range a {
		if c.Kind == Value && c.Value == "+10" {
			change = c.Item
		}
	}
	itself := change
	itself.Change = "absolute"
	g := &Gold{Chapter: 1, TextID: textID(text)}
	g.Set(change, Right, ByPerson)
	g.Set(itself, Right, ByPerson)

	if got := g.Score(a, text)[Value]; got.Needed != 1 || got.Missed != 0 || got.Right != 1 {
		t.Errorf("a run that gave one reading: %+v, want one fact needed and found", got)
	}
	b, _ := claims(t, short())
	b[len(b)-1].Subject = "Old Tobben"
	if got := g.Score(b, text)[Value]; got.Needed != 1 || got.Missed != 1 {
		t.Errorf("a run that gave neither: %+v, want one fact needed and missed", got)
	}

	// The same place is another fact for another subject.
	other := change
	other.Subject = "Ember Hammer"
	g.Set(other, Right, ByPerson)
	if got := g.Score(a, text)[Value]; got.Needed != 2 || got.Missed != 1 {
		t.Errorf("with a second subject at the place: %+v, want two facts and one missed", got)
	}
}

func TestAliasMergesJudgmentsOnOneClaim(t *testing.T) {
	text := textmatch.NewText(chapter)
	at := strings.Index(text.Norm, "14 (20/300)")
	short := Item{Kind: Value, Subject: "Anvil", Attribute: "level", Value: "14", Change: "absolute", Time: "now", At: at, Len: 2}
	long := short
	long.Subject, long.Attribute = "Tobben the Anvil", "lv"

	g := &Gold{Chapter: 1, TextID: textID(text)}
	if _, err := g.Apply("judge-1", []Suggestion{
		{Item: short, Verdict: Right, WrongAttributes: []string{"level"}},
		{Item: long, Verdict: Wrong, Note: "the window is another's"},
	}, text); err != nil {
		t.Fatal(err)
	}
	g.Set(long, Wrong, ByPerson)
	if len(g.Judgments) != 2 {
		t.Fatalf("%d judgments before the names are tied, want 2", len(g.Judgments))
	}

	// Tying the names makes the two one claim, and the person's verdict stays.
	g.Set(Item{Kind: Alias, Subject: "Anvil", Object: "Tobben the Anvil"}, Right, ByPerson)
	var values []Judgment
	for _, j := range g.Judgments {
		if j.Kind == Value {
			values = append(values, j)
		}
	}
	if len(values) != 1 {
		t.Fatalf("%d judgments on the value after the names are tied, want 1", len(values))
	}
	j := values[0]
	if j.Verdict != Wrong || j.Source != ByPerson || j.Model != Wrong || len(j.WrongAttributes) != 1 {
		t.Errorf("the judgment that stayed: %+v", j)
	}
	if got := g.Verdict(short); got != Wrong {
		t.Errorf("verdict on the claim under the other name: %q", got)
	}
	if tally := g.Tally(); tally.Wrong != 1 || tally.Right != 1 {
		t.Errorf("tally %+v, want the value once and the alias", tally)
	}
}

func TestWordingsOfOneLinkOrNameAreOneFact(t *testing.T) {
	text := textmatch.NewText(`[The Ember Strike skill has been created.] Maren used Ember Strike on the Iron Boar.`)
	link := func(object, time string) Item {
		return Item{Kind: Link, Type: "skill", Subject: "Maren", Object: object, Time: time}
	}
	name := func(s string) Item { return Item{Kind: Name, Subject: s} }
	g := &Gold{Chapter: 1, TextID: textID(text)}
	for _, it := range []Item{
		link("Ember Strike", "now"), link("Ember Strike", "past"), link("The Ember Strike skill", "now"),
		name("Ember Strike"), name("Ember Strike skill"), name("The Ember Strike skill"),
	} {
		g.Set(it, Right, ByPerson)
	}

	run := []Claim{{Item: link("Ember Strike skill", "now")}, {Item: link("Ember Strike", "past")}, {Item: name("Ember Strike")}}
	got := g.Score(run, text)
	if c := got[Link]; c.Needed != 1 || c.Missed != 0 {
		t.Errorf("links: %+v, want one fact needed and found", c)
	}
	if c := got[Name]; c.Needed != 1 || c.Missed != 0 {
		t.Errorf("names: %+v, want one fact needed and found", c)
	}
	if c := g.Score(nil, text)[Link]; c.Needed != 1 || c.Missed != 1 {
		t.Errorf("a run without the link: %+v, want one fact needed and missed", c)
	}

	// Another type, or another entity, is another fact.
	g.Set(Item{Kind: Link, Type: "item", Subject: "Maren", Object: "Ember Strike", Time: "now"}, Right, ByPerson)
	g.Set(Item{Kind: Link, Type: "skill", Subject: "Old Tobben", Object: "Ember Strike", Time: "now"}, Right, ByPerson)
	if c := g.Score(run, text)[Link]; c.Needed != 3 || c.Missed != 2 {
		t.Errorf("with two more links: %+v, want three facts and two missed", c)
	}
}
