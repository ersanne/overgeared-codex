package fold

import (
	"reflect"
	"testing"

	"overgeared-codex/internal/codex"
	"overgeared-codex/internal/novel"
)

// The mentions 1 and 2 are both Maren, and 3 and 4 are the same hammer.
var entities = map[int64]int{1: 0, 2: 0, 3: 1, 4: 1, 5: 2}

func event(id int64, chapter int, kind string, subject, object int64, with ...func(*codex.Event)) codex.Event {
	names := map[int64]string{1: "Maren", 2: "Mare", 3: "Ember Hammer", 4: "the hammer", 5: "Old Tobben"}
	e := codex.Event{ID: id, Chapter: chapter, SubjectID: subject, ObjectID: object,
		Event: novel.Event{Type: kind, Subject: names[subject], Object: names[object], Source: "system", Time: "now"}}
	for _, f := range with {
		f(&e)
	}
	return e
}

func is(attribute, value string) func(*codex.Event) {
	return func(e *codex.Event) {
		e.Values = append(e.Values, novel.Value{Attribute: attribute, Value: value, Kind: "absolute"})
	}
}

func change(attribute, value string) func(*codex.Event) {
	return func(e *codex.Event) {
		e.Values = append(e.Values, novel.Value{Attribute: attribute, Value: value, Kind: "delta"})
	}
}

func adds(attribute, value, kind string) func(*codex.Event) {
	return func(e *codex.Event) {
		e.Values = append(e.Values, novel.Value{Attribute: attribute, Value: value, Kind: kind})
	}
}

func turn(change, label string) func(*codex.Event) {
	return func(e *codex.Event) { e.Change, e.Label = change, label }
}

func said(e *codex.Event)         { e.Source = "speech" }
func past(e *codex.Event)         { e.Time = "past" }
func hypothetical(e *codex.Event) { e.Time = "hypothetical" }
func borrowed(e *codex.Event)     { e.Temporary = "Spirit Union" }
func flagged(e *codex.Event)      { e.Problems = []string{"evidence not in chapter"} }

func texts(statements []Statement) []string {
	var all []string
	for _, s := range statements {
		all = append(all, s.Value)
	}
	return all
}

func TestStats(t *testing.T) {
	for _, tt := range []struct {
		name    string
		events  []codex.Event
		value   string
		also    []string
		changes []string
	}{
		{"the latest value counts, under every name", []codex.Event{
			event(1, 1, "stat", 1, 0, is("level", "4")), event(2, 3, "stat", 2, 0, is("Level", "9"))}, "9", nil, nil},
		{"a claim does not replace what the system says", []codex.Event{
			event(1, 1, "stat", 1, 0, is("level", "4")), event(2, 3, "stat", 1, 0, is("level", "around 80"), said)}, "4", []string{"around 80"}, nil},
		{"a claim counts when nothing else is known", []codex.Event{
			event(1, 1, "stat", 1, 0, is("level", "7"), said), event(2, 3, "stat", 1, 0, is("level", "8"), said)}, "8", nil, nil},
		{"the system overrules an earlier claim", []codex.Event{
			event(1, 1, "stat", 1, 0, is("level", "80"), said), event(2, 3, "stat", 1, 0, is("level", "4"))}, "4", nil, nil},
		{"a vague value does not replace an exact one", []codex.Event{
			event(1, 1, "stat", 1, 0, is("level", "92")), event(2, 3, "stat", 1, 0, is("level", "lower than level 100"))}, "92", []string{"lower than level 100"}, nil},
		{"a word that is no hedge is a value", []codex.Event{
			event(1, 1, "stat", 1, 0, is("affinity", "30")), event(2, 3, "stat", 1, 0, is("affinity", "maximum"))}, "maximum", nil, nil},
		{"values of one chapter that disagree are both kept", []codex.Event{
			event(1, 2, "stat", 1, 0, is("level", "4")), event(2, 2, "stat", 1, 0, is("level", "5"))}, "5", []string{"4"}, nil},
		{"later changes are listed and not added", []codex.Event{
			event(1, 1, "stat", 1, 0, change("level", "1")), event(2, 2, "stat", 1, 0, is("level", "4")), event(3, 3, "stat", 1, 0, change("level", "+2"))}, "4", nil, []string{"+2"}},
		{"a bonus in brackets is no later change", []codex.Event{
			event(1, 1, "stat", 1, 0, is("level", "4"), change("level", "+2"))}, "4", nil, nil},
		{"the past, plans, passing states, flagged events and fights do not count", []codex.Event{
			event(1, 1, "stat", 1, 0, is("level", "4")), event(2, 2, "stat", 1, 0, is("level", "70"), past),
			event(3, 2, "stat", 1, 0, is("level", "71"), hypothetical), event(4, 2, "stat", 1, 0, is("level", "72"), borrowed),
			event(5, 2, "stat", 1, 0, is("level", "73"), flagged), event(6, 2, "combat", 1, 5, is("level", "74"))}, "4", nil, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := Of(0, tt.events, entities)
			if len(s.Stats) != 1 {
				t.Fatalf("got %d stats, want 1: %+v", len(s.Stats), s.Stats)
			}
			got := s.Stats[0]
			if got.Value.Value != tt.value || !reflect.DeepEqual(texts(got.Also), tt.also) || !reflect.DeepEqual(texts(got.Changes), tt.changes) {
				t.Errorf("got %q, also %q, changes %q; want %q, %q, %q", got.Value.Value, texts(got.Also), texts(got.Changes), tt.value, tt.also, tt.changes)
			}
		})
	}
}

func TestStatsAboutOthersStayApart(t *testing.T) {
	s := Of(0, []codex.Event{
		event(1, 1, "stat", 1, 5, is("affinity", "60")),
		event(2, 2, "stat", 1, 0, is("affinity", "10")),
		event(3, 3, "stat", 1, 0, change("reputation", "5")),
		event(4, 4, "stat", 1, 5, is("affinity", "70")),
	}, entities)
	// The one stated twice comes first.
	if len(s.Stats) != 2 || s.Stats[0].About.Name != "Old Tobben" || s.Stats[0].Value.Value != "70" || s.Stats[1].Value.Value != "10" {
		t.Errorf("stats: got %+v, want the affinity with Old Tobben and the other one", s.Stats)
	}
	if len(s.Loose) != 1 || s.Loose[0].Attribute != "reputation" {
		t.Errorf("only changes: got %+v, want the reputation", s.Loose)
	}
}

func TestValuesOfASkillStayWithTheirOwner(t *testing.T) {
	// The mentions 1 and 2 are both Maren, whatever the chapter calls her.
	of := func(id int64, name string) func(*codex.Event) {
		return func(e *codex.Event) { e.OwnerID, e.Owner = id, name }
	}
	events := []codex.Event{
		event(1, 1, "stat", 3, 0, is("level", "3"), of(1, "Maren")),
		event(2, 2, "stat", 4, 0, is("level", "9"), of(5, "Old Tobben")),
		event(3, 3, "stat", 3, 0, is("level", "4"), of(2, "Mare")),
		event(4, 4, "stat", 3, 0, is("rating", "rare")),
	}
	s := Of(1, events, entities)
	got := map[string]string{}
	for _, stat := range s.Stats {
		got[stat.Attribute+" of "+stat.Owner.Name] = stat.Value.Value
	}
	want := map[string]string{"level of Mare": "4", "level of Old Tobben": "9", "rating of ": "Rare"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if level := s.Level(); level != nil || len(s.AllLevels()) != 2 {
		t.Errorf("a skill at two levels has the level %+v", level)
	}
	// With one owner there is no doubt about the level.
	if level := Of(1, events[:1], entities).Level(); level == nil || level.Value.Value != "3" {
		t.Errorf("level of a skill with one owner: got %+v, want 3", level)
	}
}

func TestLinks(t *testing.T) {
	events := []codex.Event{
		event(1, 1, "item", 1, 3, is("quantity", "1")),
		event(2, 4, "item", 2, 4),
		event(3, 5, "affiliation", 1, 5, past),
		event(4, 6, "item", 5, 3, hypothetical),
		event(5, 7, "status", 1, 0),
		event(6, 8, "status", 2, 0),
		event(7, 9, "skill", 1, 5, borrowed),
		event(8, 9, "item", 1, 3, flagged),
	}
	s := Of(0, events, entities)
	if len(s.Has) != 1 || len(s.Has[0].Links) != 1 {
		t.Fatalf("has: got %+v, want one item", s.Has)
	}
	got := s.Has[0].Links[0]
	if got.To != (Ref{1, "the hammer"}) || got.First != 1 || got.Last != 4 || got.Count != 2 || got.Latest.ID != 2 {
		t.Errorf("item: got %+v", got)
	}
	if len(s.Stats) != 0 {
		t.Errorf("the quantity of an item became an attribute of its owner: %+v", s.Stats)
	}
	if len(s.Had) != 1 || s.Had[0].Type != "affiliation" {
		t.Errorf("had: got %+v, want the affiliation", s.Had)
	}
	if len(s.Status) != 2 || s.Status[0].ID != 6 {
		t.Errorf("status: got %+v, want the latest first", s.Status)
	}
	if len(s.Passing) != 1 || s.Passing[0].ID != 7 {
		t.Errorf("passing: got %+v", s.Passing)
	}
	if s.Flagged != 1 {
		t.Errorf("flagged: got %d, want 1", s.Flagged)
	}

	hammer := Of(1, events, entities)
	if len(hammer.HeldBy) != 1 || hammer.HeldBy[0].Links[0].To.Entity != 0 {
		t.Errorf("held by: got %+v, want Maren", hammer.HeldBy)
	}
	// A look back does not say that she has it no longer.
	hammer = Of(1, append(events, event(9, 10, "item", 1, 3, past)), entities)
	if len(hammer.HeldBy) != 1 || hammer.HeldBy[0].Links[0].Last != 4 {
		t.Errorf("held by after a look back: got %+v, want Maren up to chapter 4", hammer.HeldBy)
	}
}

func TestLinksThatOnlyCharactersClaim(t *testing.T) {
	events := []codex.Event{
		event(1, 1, "class", 1, 5, past),
		event(2, 2, "class", 1, 5, said),
		event(3, 3, "class", 1, 5, said),
	}
	link := Of(0, events, entities).Has[0].Links[0]
	if !link.Claim || link.First != 2 || link.Count != 2 {
		t.Errorf("got %+v, want a claim that counts from chapter 2", link)
	}
	if link = Of(0, append(events, event(4, 4, "class", 1, 5)), entities).Has[0].Links[0]; link.Claim {
		t.Errorf("got %+v, want no claim once the system says it", link)
	}
}

func TestSum(t *testing.T) {
	level := func(id int64, value, kind string) codex.Event {
		return event(id, int(id), "stat", 1, 0, adds("level", value, kind))
	}
	for _, tt := range []struct {
		name   string
		events []codex.Event
		want   string
	}{
		{"changes that last", []codex.Event{level(1, "1,004", "absolute"), level(2, "+2", "change"), level(3, "-1", "change")}, "1,005"},
		{"a change in words", []codex.Event{level(1, "4", "absolute"), level(2, "Four", "change")}, "8"},
		{"nothing since", []codex.Event{level(1, "4", "absolute")}, ""},
		{"a bonus from elsewhere is no change", []codex.Event{level(1, "4", "absolute"), level(2, "+2", "change"), level(3, "+20", "effect")}, "6"},
		{"an amount of an older prompt may be a bonus", []codex.Event{level(1, "4", "absolute"), level(2, "+2", "delta")}, ""},
		{"a share", []codex.Event{level(1, "4", "absolute"), level(2, "+2%", "change")}, ""},
		{"a vague value", []codex.Event{level(1, "about 4", "absolute"), level(2, "+2", "change")}, ""},
	} {
		if got := Of(0, tt.events, entities).Stats[0].Total(); got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestEffectsAreValuesOfAnItem(t *testing.T) {
	s := Of(1, []codex.Event{event(1, 1, "stat", 3, 0, adds("strength", "+5", "effect")), event(2, 2, "stat", 3, 0, adds("strength", "+9", "effect")),
		event(3, 2, "item", 3, 0)}, entities)
	if len(s.Stats) != 1 || s.Stats[0].Value.Value != "+9" || !s.Stats[0].Value.Effect || len(s.Stats[0].Changes) > 0 {
		t.Errorf("got %+v, want the value +9", s.Stats)
	}
	if len(s.Does) != 1 || s.Does[0].ID != 3 {
		t.Errorf("got %+v, want the event without a value", s.Does)
	}
}

func TestLinksEnd(t *testing.T) {
	given := []codex.Event{
		event(1, 1, "item", 1, 3, turn("gains", "")),
		event(2, 4, "item", 1, 3, turn("loses", "")),
		event(3, 4, "item", 5, 3, turn("gains", "")),
	}
	maren, hammer := Of(0, given, entities), Of(1, given, entities)
	if len(maren.Has) != 0 || len(maren.Had) != 1 || maren.Had[0].Links[0].Ended != "loses" {
		t.Errorf("the giver has %+v and had %+v", maren.Has, maren.Had)
	}
	if len(hammer.HeldBy) != 1 || hammer.HeldBy[0].Links[0].To.Entity != 2 || len(hammer.HadBy) != 1 {
		t.Errorf("the hammer is held by %+v and was by %+v", hammer.HeldBy, hammer.HadBy)
	}
	back := Of(0, append(given, event(4, 9, "item", 1, 3, turn("has", ""))), entities)
	if len(back.Has) != 1 || back.Has[0].Links[0].Ended != "" {
		t.Errorf("after the return the giver has %+v", back.Has)
	}
	bond := Of(0, []codex.Event{event(1, 1, "affiliation", 1, 5, turn("has", "disciple")), event(2, 2, "affiliation", 1, 5, turn("has", ""))}, entities)
	if got := bond.Has[0].Links[0].Label; got != "disciple" {
		t.Errorf("got label %q, want disciple", got)
	}
}

func TestOnlyDoubtfulEventsAreLeftOut(t *testing.T) {
	quoted := event(2, 2, "stat", 1, 0, is("level", "5"), said)
	quoted.Problems = []string{novel.QuotedProblem}
	s := Of(0, []codex.Event{event(1, 1, "stat", 1, 0, is("level", "4"), flagged), quoted}, entities)
	if s.Flagged != 1 || len(s.Stats) != 1 || s.Stats[0].Value.Value != "5" {
		t.Errorf("got %d left out and %+v, want one left out and level 5", s.Flagged, s.Stats)
	}
}

func TestThousands(t *testing.T) {
	for n, want := range map[int]string{0: "0", 999: "999", 1000: "1,000", 28500: "28,500", 1234567: "1,234,567", -950: "-950", -4200: "-4,200"} {
		if got := Thousands(n); got != want {
			t.Errorf("%d: got %s, want %s", n, got, want)
		}
	}
}
