package companion

import (
	"context"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"overgeared-codex/internal/novel"
	"overgeared-codex/internal/store"
)

// long serves a novel in which every chapter has a flagged statement, and which
// names more items than a list shows at once.
func long(t *testing.T, chapters int) string {
	t.Helper()
	ctx := context.Background()
	s, err := store.Create(ctx, filepath.Join(t.TempDir(), "codex.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	all := make([]novel.Extraction, chapters)
	for i := range all {
		bad := event("status", "Maren", "", fmt.Sprintf("Claim %d.", i+1))
		bad.Problems = []string{"evidence not in chapter"}
		all[i] = novel.Extraction{Chapter: i + 1, Entities: []novel.CheckedEntity{entity("Maren", "character")}, Events: []novel.CheckedEvent{bad}}
	}
	for i := range listedFirst + 1 {
		all[0].Entities = append(all[0].Entities, entity(fmt.Sprintf("Ring %03d", i), "item"))
	}
	if err := s.Build(ctx, store.Origin{}, all); err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer((&Server{Source: s}).Handler())
	t.Cleanup(web.Close)
	return web.URL
}

func TestFlaggedShowsTheNewestChaptersFirst(t *testing.T) {
	web := long(t, flaggedChapters+2)
	page := get(t, web+"/32/flagged", 200)
	contains(t, page, "Claim 32.", "Claim 3.", `href="/32/flagged?before=3"`, "in 32 chapters")
	lacks(t, page, "Claim 2.", "Newest flags")
	if strings.Index(page, "Claim 32.") > strings.Index(page, "Claim 31.") {
		t.Error("the newest chapter is not first")
	}

	earlier := get(t, web+"/32/flagged?before=3", 200)
	contains(t, earlier, "Claim 2.", "Claim 1.", "Newest flags")
	lacks(t, earlier, "Claim 3.", "Earlier chapters")

	contains(t, get(t, web+"/32/flagged?before=x", 200), "Claim 32.")
	contains(t, get(t, web+"/32/flagged?before=1", 200), "No flags before chapter 1.")
}

func TestLongKindsAreAskedForWhole(t *testing.T) {
	web := long(t, 1)
	page := get(t, web+"/1/entities?kind=item", 200)
	contains(t, page, "All <b>21</b> items", `href="/1/entities?all=1&amp;kind=item"`, "Ring 019")
	lacks(t, page, "Ring 020")
	page = get(t, web+"/1/entities?all=1&kind=item", 200)
	contains(t, page, "Ring 020")
	lacks(t, page, "All <b>21</b>")
	// What is looked up stays in the way to all of it.
	contains(t, get(t, web+"/1/entities?q=ring+0", 200), "21 matches", `href="/1/entities?all=1&amp;kind=item&amp;q=ring&#43;0"`)
}

func TestGoingToAChapter(t *testing.T) {
	web := site(t, 3)
	if got := read(t, web+"/3/chapters/3?to=1", 3, 303); got != "/3/chapters/1" {
		t.Errorf("got %s", got)
	}
	get(t, web+"/3/chapters/3?to=x", 404)
	contains(t, get(t, web+"/9/chapters/5", 200), "Chapter 5 has no results.")
}

func TestTheListShowsWhatIsStatedLast(t *testing.T) {
	level := func(v string) novel.Value { return novel.Value{Attribute: "level", Value: v, Kind: "absolute"} }
	rating := novel.Value{Attribute: "rating", Value: "rare", Kind: "absolute"}
	said := func(e novel.CheckedEvent) novel.CheckedEvent { e.Source = "speech"; return e }
	past := event("class", "Maren", "Squire", "Maren was a squire.")
	past.Time = "past"
	bad := event("stat", "Maren", "", "Maren is level 99.", level("99"))
	bad.Problems = []string{"evidence not in chapter"}
	v := &view{Upto: 1}
	x := novel.Extraction{Chapter: 1, Entities: []novel.CheckedEntity{
		entity("Maren", "character"), entity("Tobben", "character"), entity("Zaira", "character"),
		entity("Warden", "class"), entity("Squire", "class"), entity("Ember Hammer", "item"), entity("Tide Step", "skill"),
	}, Events: []novel.CheckedEvent{
		event("class", "Maren", "Warden", "Maren is a Warden."),
		past,
		event("stat", "Maren", "", "Maren is level 4.", level("4")),
		said(event("stat", "Maren", "", "A guess.", level("80"))),
		event("stat", "Maren", "", "Maren is over level 5.", level("over 5")),
		bad,
		said(event("stat", "Tobben", "", "A boast.", level("30"))),
		event("stat", "Zaira", "", "Zaira is high.", level("over 70")),
		event("item", "Tobben", "Ember Hammer", "Tobben has it."),
		said(event("item", "Maren", "Ember Hammer", "Maren is said to have it.")),
		event("stat", "Ember Hammer", "", "It is rare.", rating),
		event("skill", "Zaira", "Tide Step", "Zaira steps."),
	}}
	s, err := store.Create(t.Context(), filepath.Join(t.TempDir(), "codex.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.Build(t.Context(), store.Origin{}, []novel.Extraction{x}); err != nil {
		t.Fatal(err)
	}
	if v.known, err = (&Server{Source: s}).known(t.Context(), v.Upto); err != nil {
		t.Fatal(err)
	}
	got := map[string]rosterNow{}
	for i, now := range v.roster() {
		got[v.entities[i].Name] = now
	}
	check := func(what, got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("%s: got %q, want %q", what, got, want)
		}
	}
	check("class", got["Maren"].Class.Text, "Warden")
	check("level", got["Maren"].Level.Value+got["Maren"].Level.Note, "4")
	check("claimed level", got["Tobben"].Level.Value+" "+got["Tobben"].Level.Note, "30 claimed")
	check("vague level", got["Zaira"].Level.Value+" "+got["Zaira"].Level.Note, "over 70 not exact")
	check("holder", got["Ember Hammer"].Holder.Text, "Maren")
	check("rating", got["Ember Hammer"].Rating.Value, "Rare")
	check("skill holder", got["Tide Step"].Holder.Text, "Zaira")
	if !got["Ember Hammer"].HolderClaim || got["Tide Step"].HolderClaim {
		t.Error("only the tie that nothing but speech states is a claim")
	}
}
