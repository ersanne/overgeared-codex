package companion

import (
	"context"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"overgeared-codex/internal/codex"
	"overgeared-codex/internal/fold"
	"overgeared-codex/internal/novel"
	"overgeared-codex/internal/store"
)

// longSite serves a novel of 50 chapters in which Osric has a level and an
// event of a second type in every chapter.
func longSite(t *testing.T) string {
	t.Helper()
	ctx := context.Background()
	var chapters []novel.Extraction
	for n := 1; n <= 50; n++ {
		chapters = append(chapters, chapter(n,
			level("Osric", fmt.Sprint(n), fmt.Sprintf("Osric reaches %d.", n)),
			event("lore", "Osric", "", fmt.Sprintf("Lore of chapter %d.", n))))
	}
	s, err := store.Create(ctx, filepath.Join(t.TempDir(), "codex.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.Build(ctx, store.Origin{}, chapters); err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer((&Server{Source: s}).Handler())
	t.Cleanup(web.Close)
	return web.URL
}

// shown returns the events section and checks which chapters head its events.
func shown(t *testing.T, page string, first, last int) string {
	t.Helper()
	events := page[strings.Index(page, `<section id="events"`):]
	var got []string
	for _, part := range strings.Split(events, `id="chapter-`)[1:] {
		n, _, _ := strings.Cut(part, `"`)
		got = append(got, n)
	}
	var want []string
	for n := last; n >= first; n-- {
		want = append(want, fmt.Sprint(n))
	}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("got the chapters %v, want %v", got, want)
	}
	return events
}

func TestEventsOfAnEntityComeInPages(t *testing.T) {
	web := longSite(t)
	path := web + find(t, web, "45", "Osric")

	latest := shown(t, get(t, path+"?show=events", 200), 26, 45)
	contains(t, latest, `before=26&amp;show=events"`, `lore <span class="soft">45</span>`)
	lacks(t, latest, "Later chapters", "Lore of chapter 46.")

	middle := shown(t, get(t, path+"?show=events&before=26", 200), 6, 25)
	contains(t, middle, "Later chapters", `before=6&amp;show=events"`, `?show=events"`)

	oldest := shown(t, get(t, path+"?before=6", 200), 1, 5)
	contains(t, oldest, `before=26&amp;show=events"`)
	lacks(t, oldest, "Earlier chapters")

	filtered := shown(t, get(t, path+"?type=lore&before=26", 200), 6, 25)
	contains(t, filtered, `before=6&amp;show=events&amp;type=lore"`, `?show=events&amp;type=lore"`, `stat <span class="soft">45</span>`)
	lacks(t, filtered, "Osric reaches 20.")

	// A chapter to go back from that lies past the view shows no more than
	// the view holds.
	beyond := shown(t, get(t, path+"?before=999", 200), 26, 45)
	lacks(t, beyond, "Lore of chapter 46.")
}

func TestLevelChartOfAnEntity(t *testing.T) {
	web := longSite(t)
	path := web + find(t, web, "45", "Osric")
	contains(t, get(t, path, 200), `class="standing-value" data-now>45<`)
	page := get(t, path+"?show=life", 200)
	contains(t, page, `aria-label="Level from chapter 1 to 45"`, "Level 45, ch. 45", "45 stated levels")
	lacks(t, page, "Level 46")

	// One level makes no course, but stands in the head.
	first := get(t, web+find(t, web, "1", "Osric"), 200)
	contains(t, first, `class="standing-value" data-now>1<`)
	lacks(t, first, `id="life"`, "stated level")
}

func TestSameNamesOfAGroupMerge(t *testing.T) {
	name := func(r fold.Ref) string { return r.Name }
	link := func(entity int, name string, first, last int, claim bool) fold.Link {
		return fold.Link{To: fold.Ref{Entity: entity, Name: name}, First: first, Last: last, Count: 2, Claim: claim,
			Latest: codex.Event{ID: int64(last), Chapter: last}}
	}
	got := mergeSame([]fold.Group{
		{Type: "skill", Links: []fold.Link{
			link(-1, "Ashen Step", 9, 9, true),
			link(3, "Ashen Step", 2, 7, false),
			link(4, "Tide Ward", 1, 1, true),
			link(-1, "tide ward", 5, 5, true),
			// Two entities share this name, so nothing is put together.
			link(5, "Dusk", 4, 4, false), link(6, "Dusk", 3, 3, false), link(-1, "Dusk", 2, 2, false),
		}},
		{Type: "item", Links: []fold.Link{link(-1, "Ashen Step", 8, 8, false)}},
	}, name)

	want := []fold.Link{
		{To: fold.Ref{Entity: 3, Name: "Ashen Step"}, First: 2, Last: 9, Count: 4},
		{To: fold.Ref{Entity: 4, Name: "Tide Ward"}, First: 1, Last: 5, Count: 4, Claim: true},
		{To: fold.Ref{Entity: 5, Name: "Dusk"}, First: 4, Last: 4, Count: 2},
		{To: fold.Ref{Entity: 6, Name: "Dusk"}, First: 3, Last: 3, Count: 2},
		{To: fold.Ref{Entity: -1, Name: "Dusk"}, First: 2, Last: 2, Count: 2},
	}
	if len(got) != 2 || len(got[0].Links) != len(want) || len(got[1].Links) != 1 {
		t.Fatalf("got %+v", got)
	}
	for i, l := range got[0].Links {
		w := want[i]
		if l.To != w.To || l.First != w.First || l.Last != w.Last || l.Count != w.Count || l.Claim != w.Claim || l.Latest.Chapter != w.Last {
			t.Errorf("link %d: got %+v, want %+v", i, l, w)
		}
	}
}

func TestASkillShowsTheVersionOfEachOwner(t *testing.T) {
	ctx := context.Background()
	version := func(owner, summary string, values ...novel.Value) novel.CheckedEvent {
		e := event("stat", "Ember Strike", "", summary, values...)
		e.Owner = owner
		return e
	}
	value := func(attribute, v string) novel.Value {
		return novel.Value{Attribute: attribute, Value: v, Kind: "absolute"}
	}
	people := []novel.CheckedEntity{entity("Maren", "character"), entity("Orlin", "character"), entity("Ember Strike", "skill"), entity("Frost Veil", "skill")}
	s, err := store.Create(ctx, filepath.Join(t.TempDir(), "codex.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	frost := event("stat", "Frost Veil", "", "Orlin's veil is at level 6.", value("level", "6"))
	frost.Owner = "Orlin"
	err = s.Build(ctx, store.Origin{}, []novel.Extraction{
		{Chapter: 1, Entities: people, Events: []novel.CheckedEvent{
			version("Maren", "Maren's strike is at level 2.", value("level", "2"), value("mana cost", "20")),
			version("", "The strike is rare.", value("rating", "rare")), frost}},
		{Chapter: 2, Entities: people, Events: []novel.CheckedEvent{version("Orlin", "Orlin's strike is at level 8.", value("level", "8"))}},
	})
	if err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer((&Server{Source: s}).Handler())
	t.Cleanup(web.Close)

	// One owner leaves no doubt about the level.
	first := get(t, web.URL+find(t, web.URL, "1", "Ember Strike"), 200)
	contains(t, first, `class="standing-value">2<`)
	lacks(t, first, "Orlin's strike")

	strike := find(t, web.URL, "2", "Ember Strike")
	page := get(t, web.URL+strike, 200)
	values := get(t, web.URL+strike+"?show=values", 200)
	lacks(t, page, `class="standing-value"`)
	contains(t, page, "rarity-rare")
	window := values[strings.Index(values, `class="window-name"`):]
	versions := strings.Split(window, `<h4 class="version">`)
	if len(versions) != 3 {
		t.Fatalf("got %d versions, want 2", len(versions)-1)
	}
	contains(t, versions[1], ">Orlin</a> has it", "<b>8</b>")
	lacks(t, versions[1], "Maren", "<b>2</b>")
	contains(t, versions[2], ">Maren</a> has it", "<b>2</b>", "<b>20</b>")
	contains(t, page[strings.Index(page, `<section id="events"`):], ">Orlin</a> has it")

	// What changed names both levels, although they are of one skill.
	contains(t, get(t, web.URL+"/2", 200), "Maren&#39;s strike is at level 2.", "Orlin&#39;s strike is at level 8.")

	// The two versions stay apart in a comparison, too.
	id := func(path string) string { return path[strings.LastIndex(path, "/")+1:] }
	compared := get(t, web.URL+"/2/compare?a="+id(strike)+"&b="+id(find(t, web.URL, "2", "Frost Veil")), 200)
	contains(t, compared, `>Maren</a></span></th>`, `>Orlin</a></span></th>`, "<b>6</b>", "one for each owner")
}
