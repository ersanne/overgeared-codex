package companion

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"overgeared-codex/internal/corpus"
	"overgeared-codex/internal/jsonfile"
	"overgeared-codex/internal/library"
	"overgeared-codex/internal/names"
	"overgeared-codex/internal/novel"
	"overgeared-codex/internal/store"
)

// realms serves a city, a country that is destroyed in chapter 3 and what is
// around them, with forms to correct.
func realms(t *testing.T, links ...names.Sorting) (*library.Library, string) {
	t.Helper()
	dir := t.TempDir()
	origin := store.Origin{Results: filepath.Join(dir, "results"), Corrections: filepath.Join(dir, "corrections")}
	fall := novel.CheckedEvent{Event: novel.Event{Type: "status", Subject: "Tide Court", Change: "none", Label: "destroyed", Source: "narration", Time: "now",
		Summary: "The Tide Court is destroyed.", Values: []novel.Value{}}}
	all := []novel.CheckedEntity{entity("Saltmere", "place"), entity("Tide Court", "faction"), entity("Morrowfen", "place")}
	numbers := []int{1, 2, 3, 4}
	for _, x := range []novel.Extraction{{Chapter: 1, Entities: all}, {Chapter: 2, Entities: all},
		{Chapter: 3, Entities: all, Events: []novel.CheckedEvent{fall}}, {Chapter: 4, Entities: append(all[:3:3], entity("Vantry", "faction"))}} {
		if err := jsonfile.Write(corpus.Path(origin.Results, x.Chapter), x); err != nil {
			t.Fatal(err)
		}
	}
	s, err := store.Create(t.Context(), filepath.Join(dir, "codex.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if _, _, err := library.Build(t.Context(), s, origin, numbers); err != nil {
		t.Fatal(err)
	}
	l, err := library.Of(t.Context(), s)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Sort(t.Context(), links...); err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer((&Server{Source: l, Editor: l}).Handler())
	t.Cleanup(web.Close)
	return l, web.URL
}

func belongs(outer string, from int) names.Sorting {
	return names.Sorting{Name: names.Of("Saltmere", "place"), Field: names.AsPart, Value: outer, ValueFamily: "place", From: from, By: names.ByPerson}
}

func TestLinksEndWithTheOuter(t *testing.T) {
	for _, tt := range []struct {
		links []names.Sorting
		upto  string
		want  string
	}{
		{[]names.Sorting{belongs("Tide Court", 1)}, "2", "Tide Court"},
		{[]names.Sorting{belongs("Tide Court", 1)}, "3", ""},
		{[]names.Sorting{belongs("Tide Court", 1), belongs("Vantry", 4)}, "4", "Vantry"},
		{[]names.Sorting{belongs("Tide Court", 4)}, "4", "Tide Court"},
	} {
		_, web := realms(t, tt.links...)
		page := get(t, web+find(t, web, tt.upto, "Saltmere"), 200)
		if tt.want == "" {
			lacks(t, page, "Belongs to")
		} else {
			contains(t, page, "Belongs to", tt.want)
		}
	}
}

func TestEditLinks(t *testing.T) {
	l, web := realms(t, belongs("Vantry", 4))
	c := reader(t, web, 3)
	path := find(t, web, "2", "Saltmere")
	id := path[strings.LastIndex(path, "/")+1:]
	address := web + "/2/edit/links?id=" + id
	page, _ := open(t, c, address)
	lacks(t, page, "Vantry", "Forget")
	page, _ = open(t, c, web+path)
	contains(t, page, "/2/edit/links?id="+id)

	form := func(says, other, from string) url.Values {
		return url.Values{"says": {says}, "other": {other}, "from": {from}}
	}
	for _, tt := range []struct {
		form url.Values
		want string
	}{
		{form("in", "Vantry", "2"), "no chapter that you have read lists"},
		{form("in", "Morrowfen", "4"), "known by chapter 2"},
		{form("near", "Morrowfen", "2"), "say whether"},
		{form("in", "Saltmere", "2"), "the same or inside"},
	} {
		page, _ = submit(t, c, address, tt.form)
		contains(t, page, tt.want)
	}
	submit(t, c, address, form("in", "Morrowfen", ""))
	page, _ = submit(t, c, address, form("part", "Tide Court (faction)", "2"))
	contains(t, page, "lies in", "Morrowfen", "belongs to", "Tide Court", "Forget")

	// What a later chapter says is kept and stays out of sight.
	have, err := l.Sortings(t.Context())
	if err != nil || len(have) != 3 {
		t.Fatalf("got %+v, %v; want three links", have, err)
	}
	morrowfen := find(t, web, "2", "Morrowfen")
	page, _ = submit(t, c, web+"/2/edit/links?id="+morrowfen[strings.LastIndex(morrowfen, "/")+1:], form("in", "Saltmere", "2"))
	contains(t, page, "the same or inside")

	forget := regexp.MustCompile(`(?s)name="forget" value="([^"]*)"`)
	page, _ = open(t, c, address)
	found := forget.FindStringSubmatch(page)
	if found == nil {
		t.Fatal("no link can be taken back")
	}
	// A browser sends line breaks as CR and LF.
	submit(t, c, address, url.Values{"forget": {strings.ReplaceAll(strings.ReplaceAll(found[1], "&#10;", "\n"), "\n", "\r\n")}})
	if have, _ = l.Sortings(t.Context()); len(have) != 2 {
		t.Errorf("got %+v after one was taken back", have)
	}
	if _, res := open(t, c, web+"/2/edit/links?id=99999"); res.StatusCode != http.StatusNotFound {
		t.Errorf("got status %d for something unknown", res.StatusCode)
	}
}

func TestPartsUntilTheEnd(t *testing.T) {
	over := belongs("Tide Court", 3)
	over.Label = "former"
	for _, tt := range []struct {
		name  string
		links []names.Sorting
		upto  string
		lost  bool
	}{
		{"before the end", []names.Sorting{belongs("Tide Court", 1)}, "2", false},
		{"at the end", []names.Sorting{belongs("Tide Court", 1)}, "3", true},
		{"conquered later", []names.Sorting{belongs("Tide Court", 1), belongs("Vantry", 4)}, "4", true},
		{"conquered in the same chapter", []names.Sorting{belongs("Tide Court", 1), belongs("Morrowfen", 3)}, "3", true},
		{"over with the end", []names.Sorting{belongs("Tide Court", 1), over}, "3", true},
		{"left before the end", []names.Sorting{belongs("Tide Court", 1), belongs("Morrowfen", 2)}, "3", false},
		{"part of the ruins", []names.Sorting{belongs("Tide Court", 4)}, "4", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, web := realms(t, tt.links...)
			path := find(t, web, tt.upto, "Tide Court")
			id := path[strings.LastIndex(path, "/")+1:]
			for _, address := range []string{path, "/" + tt.upto + "/factions?of=" + id} {
				page := get(t, web+address, 200)
				if tt.lost {
					contains(t, page, "Saltmere", "until the end")
				} else {
					lacks(t, page, "until the end")
				}
			}
		})
	}
}

func TestPlacesPage(t *testing.T) {
	lies := belongs("Morrowfen", 2)
	lies.Field = names.AsIn
	_, web := realms(t, lies, belongs("Tide Court", 1))
	// Without a link every place stands by itself.
	page := get(t, web+"/1/places", 200)
	contains(t, page, ">Saltmere</span>", ">Morrowfen</span>", "belongs to Tide Court")
	lacks(t, page, "data-nest", ">Tide Court</span>")

	page = get(t, web+"/2/places", 200)
	inOrder(t, page, "data-nest", ">Morrowfen</span>", "1 in it", "<details open>", ">Saltmere</span>", "belongs to Tide Court", "data-pane", "In it", "Saltmere")
	lacks(t, page, "On their own")
	path := find(t, web, "2", "Saltmere")
	pane := after(t, get(t, web+"/2/places?of="+path[strings.LastIndex(path, "/")+1:], 200), "data-pane")
	inOrder(t, pane, `data-page>Saltmere</a>`, "Lies in", "Morrowfen", "Belongs to", "Tide Court")
	lacks(t, get(t, web+"/3/places", 200), "belongs to Tide Court")
}

// The ground of a country that was destroyed is where it was.
func TestPlacesStayInWhatEnded(t *testing.T) {
	lies := belongs("Tide Court", 1)
	lies.Field = names.AsIn
	_, web := realms(t, lies)
	page := get(t, web+"/3/places", 200)
	inOrder(t, page, "data-nest", ">Tide Court</span>", "destroyed as of ch. 3", ">Saltmere</span>", "On their own", ">Morrowfen</span>")
	path := find(t, web, "3", "Saltmere")
	inOrder(t, get(t, web+path, 200), "Lies in", "Tide Court", "until the end")
}

func inside(field, inner, outer string) names.Sorting {
	return names.Sorting{Name: names.Of(inner, "place"), Field: field, Value: outer, ValueFamily: "place", From: 1, By: names.ByPerson}
}

func TestPathAndListsOfWhatIsInside(t *testing.T) {
	_, web := realms(t, inside(names.AsIn, "Saltmere", "Tide Court"), inside(names.AsIn, "Tide Court", "Morrowfen"))
	path := func(page string) string {
		_, rest, _ := strings.Cut(page, `<nav class="path"`)
		nav, _, _ := strings.Cut(rest, "</nav>")
		return nav
	}
	saltmere := web + find(t, web, "2", "Saltmere")
	for _, show := range []string{"", "?show=events", "?show=has"} {
		inOrder(t, path(get(t, saltmere+show, 200)), "Lies in", ">Morrowfen</a>", ">Tide Court</a>")
	}
	morrowfen := get(t, web+find(t, web, "2", "Morrowfen")+"?show=has", 200)
	inOrder(t, morrowfen, `<span class="fold-name">In it</span>`, `id="inside"`, ">Tide Court</a>", "1 in it")
	lacks(t, morrowfen, `class="path"`)
	contains(t, path(get(t, web+find(t, web, "3", "Saltmere"), 200)), ">Tide Court</a>", "until the end")

	// Without what surrounds it, the path names what it belongs to.
	_, web = realms(t, belongs("Tide Court", 1))
	inOrder(t, path(get(t, web+find(t, web, "2", "Saltmere"), 200)), "Belongs to", ">Tide Court</a>")
}

func TestIndexStandsAsTree(t *testing.T) {
	_, web := realms(t, inside(names.AsIn, "Saltmere", "Tide Court"), inside(names.AsIn, "Tide Court", "Morrowfen"))
	// The one between them is a faction, which the list of places leaves out.
	page := get(t, web+"/2/entities?kind=place", 200)
	inOrder(t, page, ">Lies in</th>", ">Morrowfen</a>", `<tr class="deep-1">`, ">Saltmere</a>", ">Tide Court</a>")
}

func TestAsTree(t *testing.T) {
	in := map[int]int{1: 0, 2: 1, 4: 2, 5: 9}
	for _, tt := range []struct {
		listed []int
		want   []branch
	}{
		{[]int{4, 3, 2, 1, 0}, []branch{{3, 0}, {0, 0}, {1, 1}, {2, 2}, {4, 3}}},
		{[]int{0, 2, 4, 5}, []branch{{0, 0}, {2, 1}, {4, 2}, {5, 0}}},
		{nil, nil},
	} {
		if got := asTree(in, tt.listed); !slices.Equal(got, tt.want) {
			t.Errorf("asTree(%v) = %v, want %v", tt.listed, got, tt.want)
		}
	}
}

func TestFactionsShowAllLevels(t *testing.T) {
	s, err := store.Create(t.Context(), filepath.Join(t.TempDir(), "codex.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.Build(t.Context(), store.Origin{}, []novel.Extraction{{Chapter: 1, Entities: []novel.CheckedEntity{
		entity("Lantern Scouts", "faction"), entity("Lanterns", "faction"), entity("Tide Court", "faction")}}}); err != nil {
		t.Fatal(err)
	}
	record := func(name, field, value string) names.Sorting {
		return names.Sorting{Name: names.Of(name, "faction"), Field: field, Value: value}
	}
	if err := s.SetSortings(t.Context(), []names.Sorting{
		record("Lantern Scouts", names.AsPart, "Lanterns"), record("Lanterns", names.AsPart, "Tide Court"),
		record("Lantern Scouts", names.AsSort, "guild"), record("Lanterns", names.AsSort, "order"), record("Tide Court", names.AsSort, "country"),
	}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer((&Server{Source: s}).Handler())
	t.Cleanup(server.Close)
	rows := func(address string) string {
		page, _, _ := strings.Cut(get(t, server.URL+address, 200), "data-pane")
		return page
	}
	inOrder(t, rows("/1/factions"), ">Tide Court</span>", "branch deep-1", ">Lanterns</span>", "branch deep-2", ">Lantern Scouts</span>")
	one := rows("/1/factions?sort=guild")
	contains(t, one, ">Lantern Scouts</span>", "part of Lanterns")
	lacks(t, one, "row branch")
}
