package extract

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"overgeared-codex/internal/corpus"
	"overgeared-codex/internal/novel"
)

const gapChapter = `Maren lifted the lid. "Is it mine?"

[Ember Hammer]

Rating: Rare

Attack Power: 90 Durability: 40/40

* All stats Strength +5

[The quest 'Cold Iron' has been created.]

Quest Reward: 30 silver nails.

[You have dealt 420 damage.]

[Would you like to accept the quest?]

[12 gold has been acquired.]

[Good morning.]

The hammer weighed 3 stones.`

func TestGaps(t *testing.T) {
	x := novel.Extraction{Events: []novel.CheckedEvent{
		// A quote that leaves out lines of a window covers only the others.
		{Event: novel.Event{Evidence: "Rating: Rare ... * All stats Strength +5"}},
		{Event: novel.Event{Evidence: "a quote that the chapter does not hold"}},
	}}
	want := []string{"Attack Power: 90 Durability: 40/40", "[The quest 'Cold Iron' has been created.]", "Quest Reward: 30 silver nails."}
	if got := Gaps(x, gapChapter); !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestFill(t *testing.T) {
	entity := func(name, kind string) novel.Entity {
		return novel.Entity{Name: name, Named: true, Kind: kind, Aliases: []string{}}
	}
	rating := novel.Event{Type: "stat", Subject: "Ember Hammer", Change: "none", Source: "system", Time: "now", Evidence: "Rating: Rare",
		Values: []novel.Value{{Attribute: "rating", Value: "Rare", Kind: "absolute"}}}
	attack := rating
	attack.Subject, attack.Evidence = "ember hammer", "Attack Power: 90"
	attack.Values = []novel.Value{{Attribute: "attack power", Value: "90", Kind: "absolute"}}
	invented := rating
	invented.Subject, invented.Evidence = "Cold Iron", "The quest is worth 100 points."
	api := &fakeAPI{reply: message("end_turn", novel.Output{
		// What is there already is not added again.
		Entities: []novel.Entity{entity("Ember Hammer", "item"), entity("Cold Iron", "quest")},
		Events:   []novel.Event{rating, attack, invented},
	})}
	x := novel.Extraction{Chapter: 7, Prompt: PromptID(), Usage: novel.Usage{Output: 1000},
		Entities: []novel.CheckedEntity{{Entity: entity("Ember Hammer", "item")}},
		Events:   []novel.CheckedEvent{{Event: rating}}}

	got, used, err := api.extractor(t).Fill(context.Background(), x, corpus.Chapter{Number: 7, Text: gapChapter}, []string{"Quest Reward: 30 silver nails."})
	if err != nil {
		t.Fatal(err)
	}
	if !got.Filled || used.Output != 200 || got.Usage.Output != 1200 || got.Prompt != PromptID() {
		t.Errorf("got filled %v, used %+v, in total %+v", got.Filled, used, got.Usage)
	}
	if len(x.Events) != 1 || len(got.Entities) != 2 || len(got.Events) != 3 {
		t.Fatalf("got %d entities and %d events, want 2 and 3", len(got.Entities), len(got.Events))
	}
	if e := got.Events[1]; e.Subject != "Ember Hammer" || len(e.Problems) > 0 {
		t.Errorf("got %+v, want an event of the listed Ember Hammer without problems", e)
	}
	if !reflect.DeepEqual(got.Events[2].Problems, []string{novel.EvidenceProblem, novel.ValueProblem("Rare")}) {
		t.Errorf("the answer was not checked: %q", got.Events[2].Problems)
	}
	question := api.body["messages"].([]any)[0].(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.Contains(question, "<left_out>\nQuest Reward: 30 silver nails.\n</left_out>") {
		t.Errorf("the question does not hold the line that was left out: %s", question)
	}
}
