package companion

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"overgeared-codex/internal/names"
	"overgeared-codex/internal/novel"
	"overgeared-codex/internal/store"
)

func entity(name, kind string, aliases ...string) novel.CheckedEntity {
	return novel.CheckedEntity{Entity: novel.Entity{Name: name, Named: true, Kind: kind, Aliases: aliases, Description: "About " + name + "."}}
}

func event(kind, subject, object, summary string, values ...novel.Value) novel.CheckedEvent {
	return novel.CheckedEvent{Event: novel.Event{Type: kind, Subject: subject, Object: object, Source: "system", Time: "now",
		Summary: summary, Evidence: "Quote: " + summary, Values: values}}
}

// story has four chapters. The second gives an alias that the third lists as
// an entity of its own, and the third reveals that Mare is Maren.
func story() []novel.Extraction {
	level := func(v string) novel.Value { return novel.Value{Attribute: "level", Value: v, Kind: "absolute"} }
	borrowed := event("class", "Maren", "Frost Sage", "Maren is a Frost Sage for now.")
	borrowed.Temporary = "Spirit Union"
	claim := event("stat", "Maren", "", "Tobben guesses her level.", level("80"))
	claim.Source = "speech"
	invented := event("stat", "Maren", "", "Maren is level 99.", level("99"))
	invented.Problems = []string{"evidence not in chapter"}
	stranger := entity("the masked knight", "character")
	stranger.Named = false
	unlisted := entity("Quillon", "character")
	unlisted.Problems = []string{novel.NameProblem}
	return []novel.Extraction{
		{Chapter: 1, Entities: []novel.CheckedEntity{entity("Maren", "character"), entity("Ember Hammer", "item"), stranger},
			Events: []novel.CheckedEvent{
				event("stat", "Maren", "", "Maren reaches level 4.", level("4")),
				event("item", "Maren", "Ember Hammer", "Maren <b>lifts</b> the hammer."),
				event("status", "the masked knight", "", "The masked knight falls."),
			}},
		{Chapter: 2, Entities: []novel.CheckedEntity{entity("Maren", "character", "Red Captain"), entity("Mare", "character"), entity("Frost Sage", "class"), unlisted},
			Events: []novel.CheckedEvent{claim, invented, borrowed, event("stat", "Mare", "", "Mare is level 6.", level("6"))}},
		{Chapter: 3, Entities: []novel.CheckedEntity{entity("Maren", "character"), entity("Red Captain", "character"), entity("Zaira", "character")},
			Events: []novel.CheckedEvent{event("stat", "Maren", "", "Maren reaches level 7.", level("7")), event("combat", "Zaira", "Maren", "Zaira wins.")}},
		{Chapter: 4, Entities: []novel.CheckedEntity{entity("Maren", "character"), entity("Zaira", "character"), entity("Ilvane", "place")},
			Events: []novel.CheckedEvent{event("stat", "Maren", "", "Maren reaches level 12.", level("12")), event("combat", "Maren", "Zaira", "Maren strikes back.")}},
	}
}

// site serves the first chapters of the novel.
func site(t *testing.T, chapters int) string {
	t.Helper()
	ctx := context.Background()
	s, err := store.Create(ctx, filepath.Join(t.TempDir(), "codex.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.Build(ctx, store.Origin{}, story()[:chapters]); err != nil {
		t.Fatal(err)
	}
	reveal := names.Decision{Pair: names.NewPair(names.Of("Maren", "character"), names.Of("Mare", "character")), Verdict: names.Same, From: 3, By: names.ByPerson}
	if err := s.Decide(ctx, reveal); err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer((&Server{Source: s}).Handler())
	t.Cleanup(web.Close)
	return web.URL
}

// get requests a page as a reader whose bookmark is the chapter that the
// page shows.
func get(t *testing.T, address string, status int) string {
	t.Helper()
	u, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	view, _, _ := strings.Cut(strings.TrimPrefix(u.Path, "/"), "/")
	bookmarked, _ := strconv.Atoi(view)
	return read(t, address, bookmarked, status)
}

// read requests a page with a bookmark, or without one if it is 0. It does
// not follow redirects, and returns the target of one instead of the page.
func read(t *testing.T, address string, bookmarked, status int) string {
	t.Helper()
	code, body := request(t, address, bookmarked)
	if code != status {
		t.Errorf("%s with bookmark %d: got status %d, want %d", address, bookmarked, code, status)
	}
	return body
}

func request(t *testing.T, address string, bookmarked int) (int, string) {
	t.Helper()
	req, err := http.NewRequest("GET", address, nil)
	if err != nil {
		t.Fatal(err)
	}
	if bookmarked > 0 {
		req.AddCookie(&http.Cookie{Name: "bookmark", Value: strconv.Itoa(bookmarked)})
	}
	res, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if to := res.Header.Get("Location"); to != "" {
		return res.StatusCode, to
	}
	return res.StatusCode, string(body)
}

// find returns the path of the page of an entity.
func find(t *testing.T, web, upto, name string) string {
	t.Helper()
	var entries []indexEntry
	if err := json.Unmarshal([]byte(get(t, web+"/"+upto+"/index.json", 200)), &entries); err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name == name {
			return "/" + upto + "/entities/" + strconv.FormatInt(e.ID, 10)
		}
	}
	t.Fatalf("the index of chapter %s does not hold %s", upto, name)
	return ""
}

func contains(t *testing.T, page string, want ...string) {
	t.Helper()
	for _, s := range want {
		if !strings.Contains(page, s) {
			t.Errorf("the page does not hold %q", s)
		}
	}
}

func lacks(t *testing.T, page string, unwanted ...string) {
	t.Helper()
	for _, s := range unwanted {
		if strings.Contains(page, s) {
			t.Errorf("the page holds %q", s)
		}
	}
}

// What later chapters say must not matter at all, so a database that ends at
// the reader's chapter gives the same pages. Only the notice how far the
// results reach may differ, and it does not show here.
func TestLaterChaptersChangeNothing(t *testing.T) {
	whole := site(t, 4)
	for bookmarked := 1; bookmarked <= 3; bookmarked++ {
		cut := site(t, bookmarked)
		for view := 1; view <= bookmarked; view++ {
			prefix := "/" + strconv.Itoa(view)
			paths := []string{"", "/entities", "/entities?q=ma", "/entities?q=red+captain", "/flagged", "/compare", "/index.json"}
			for chapter := 1; chapter <= 4; chapter++ {
				paths = append(paths, "/chapters/"+strconv.Itoa(chapter))
			}
			for id := 1; id <= 16; id++ {
				paths = append(paths, "/entities/"+strconv.Itoa(id), "/compare?a=1&b="+strconv.Itoa(id))
				for _, part := range []string{"life", "values", "has", "ties", "events"} {
					paths = append(paths, "/entities/"+strconv.Itoa(id)+"?show="+part)
				}
			}
			// The page past the bookmark.
			paths = append(paths, "/../"+strconv.Itoa(bookmarked+1)+"/entities")
			for _, path := range paths {
				full := prefix + path
				if _, past, ok := strings.Cut(path, "/.."); ok {
					full = past
				}
				aStatus, a := request(t, whole+full, bookmarked)
				bStatus, b := request(t, cut+full, bookmarked)
				if aStatus != bStatus || a != b {
					t.Errorf("%s with bookmark %d differs with later chapters in the database: %d\n%s\n--- without them: %d\n%s", full, bookmarked, aStatus, a, bStatus, b)
				}
			}
		}
	}
}

func TestEntityPage(t *testing.T) {
	web := site(t, 3)
	parts := func(chapter string) string {
		path := web + find(t, web, chapter, "Maren")
		return get(t, path, 200) + get(t, path+"?show=values", 200) + get(t, path+"?show=has", 200)
	}
	second := parts("2")
	contains(t, second, "<b>4</b>", "also stated: 80 (speech, ch. 2)", "Red Captain", "temporary: Spirit Union",
		"evidence not in chapter", "1 flagged event", "Quote: Maren reaches level 4.", "&lt;b&gt;lifts&lt;/b&gt;")
	lacks(t, second, "Mare is level 6.", "Zaira", "level 7", "<b>lifts</b>")

	third := parts("3")
	contains(t, third, "<b>7</b>", "Mare is level 6.", "Zaira wins.")

	stats := get(t, web+find(t, web, "3", "Maren")+"?type=combat", 200)
	events := stats[strings.Index(stats, `id="events"`):]
	contains(t, events, "Zaira wins.")
	lacks(t, events, "Maren reaches level 7.")
}

func TestChapterAndFlaggedPages(t *testing.T) {
	web := site(t, 3)
	contains(t, get(t, web+"/3/chapters/1", 200), "the masked knight", "The masked knight falls.", "unnamed")
	contains(t, get(t, web+"/3/chapters/2", 200), "Quillon", novel.NameProblem)
	flagged := get(t, web+"/3/flagged", 200)
	contains(t, flagged, "Maren is level 99.", "Quillon")
	lacks(t, flagged, "Maren reaches level 4.")
	lacks(t, get(t, web+"/3/entities", 200), "Quillon", "the masked knight")
}

func TestUnknownPages(t *testing.T) {
	web := site(t, 3)
	zaira := strings.TrimPrefix(find(t, web, "3", "Zaira"), "/3")
	// An entity of a later chapter looks like one that does not exist.
	if later, never := get(t, web+"/2"+zaira, 404), get(t, web+"/2/entities/999", 404); strings.ReplaceAll(later, strings.TrimPrefix(zaira, "/entities/"), "999") != never {
		t.Errorf("the page tells that a later chapter has the entity:\n%s\n---\n%s", later, never)
	}
	// The page of a later chapter leads to the chapter of the view, whether
	// or not the later one exists.
	get(t, web+"/2/chapters/3", 303)
	get(t, web+"/2/chapters/99", 303)
	get(t, web+"/0/entities", 404)
	get(t, web+"/x/entities", 404)
	// The pages that exist still work afterwards.
	contains(t, get(t, web+"/2/entities", 200), "Maren")
	contains(t, get(t, web+"/2/chapters/2", 200), "Mare is level 6.")
	contains(t, get(t, web+"/9/entities", 200), "The results reach chapter 3", "Zaira")
}

// names are those of the novel, and what only its chapters say.
var novelNames = []string{"Maren", "Ember Hammer", "masked knight", "Red Captain", "Mare", "Frost Sage", "Quillon", "Zaira", "Ilvane"}

func TestChoosingAChapter(t *testing.T) {
	web := site(t, 3)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	visit := func(res *http.Response, err error) (string, int) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.Request.URL.RequestURI(), res.StatusCode
	}
	set := func(chapter, page, from string) (string, int) {
		t.Helper()
		form := url.Values{"chapter": {chapter}, "page": {page}}
		req, err := http.NewRequest("POST", web+"/bookmark", strings.NewReader(form.Encode()))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if from != "" {
			req.Header.Set("Sec-Fetch-Site", from)
		}
		return visit(client.Do(req))
	}
	is := func(step string, want string, status int) func(string, int) {
		return func(got string, code int) {
			t.Helper()
			if got != want || code != status {
				t.Errorf("%s: got %s with status %d, want %s with %d", step, got, code, want, status)
			}
		}
	}

	is("asks, and names no chapter by itself", "/", 200)(visit(client.Get(web + "/")))
	is("a bad chapter", "/bookmark", 400)(set("0", "", ""))
	is("another site", "/bookmark", 403)(set("3", "", "cross-site"))
	is("another host of the site", "/bookmark", 403)(set("3", "", "same-site"))
	is("still asks", "/", 200)(visit(client.Get(web + "/")))
	is("first bookmark", "/2", 200)(set("2", "", "same-origin"))
	is("returns", "/2", 200)(visit(client.Get(web + "/")))
	is("past the bookmark", "/3/entities", 403)(visit(client.Get(web + "/3/entities")))
	is("an earlier chapter", "/1/entities", 200)(visit(client.Get(web + "/1/entities")))
	is("moving the view", "/1/chapters/1", 200)(visit(client.Get(web + "/go?view=1&page=/chapters/1")))
	is("a view past the bookmark", "/3/entities", 403)(visit(client.Get(web + "/go?view=3&page=/entities")))
	is("the old address sets nothing", "/go?upto=3", 400)(visit(client.Get(web + "/go?upto=3")))
	is("the view moved no bookmark", "/2", 200)(visit(client.Get(web + "/")))
	is("stays on the page", "/3/entities?kind=item", 200)(set("3", "/entities?kind=item", "none"))
	is("now read", "/3/entities", 200)(visit(client.Get(web + "/3/entities")))
	is("no other site", "/3/example.com/", 404)(set("3", "//example.com/", ""))
	is("no address", "/1", 200)(set("1", "https://example.com/", ""))
}

func TestWithoutABookmark(t *testing.T) {
	web := site(t, 3)
	for _, path := range []string{"/3", "/3/entities", "/3/entities?q=maren", "/3/entities/1", "/3/compare", "/3/chapters/1", "/3/flagged", "/3/index.json"} {
		page := read(t, web+path, 0, 200)
		contains(t, page, "Where are you in the novel?", `name="page"`)
		lacks(t, page, novelNames...)
		lacks(t, page, "The results reach")
	}
	contains(t, read(t, web+"/3/entities", 0, 200), `name="page" value="/entities"`)
}

func TestPastTheBookmark(t *testing.T) {
	web := site(t, 3)
	for _, path := range []string{"/3", "/3/entities", "/3/entities/1", "/3/compare", "/3/chapters/1", "/3/flagged", "/3/index.json"} {
		page := read(t, web+path, 2, 403)
		contains(t, page, "Chapter 3 is past your bookmark", `action="/bookmark" method="post"`, `href="/2"`)
		lacks(t, page, novelNames...)
		lacks(t, page, "results", "Timeline")
	}
	read(t, web+"/1/entities", 2, 200)
	read(t, web+"/2/entities", 2, 200)
}

func TestTimelineReachesTheBookmark(t *testing.T) {
	web := site(t, 4)
	page := read(t, web+"/1/entities", 3, 200)
	start, end := strings.Index(page, `<section class="timeline land"`), strings.Index(page, "<h1>")
	if start < 0 || end < start {
		t.Fatalf("no timeline:\n%s", page)
	}
	timeline, body := page[start:end], page[end:]
	contains(t, timeline, `data-from="1" data-to="3" data-view="1" data-max="7"`, "Maren",
		`data-chapter="1" data-level="4"`, `data-chapter="2" data-level="6"`, `data-chapter="3" data-level="7"`,
		"/go?view=3&amp;page=/chapters/3", `data-chapter="3" data-events="2"`)
	lacks(t, timeline, `data-level="80"`, `data-level="99"`, `data-level="12"`, `data-chapter="4"`, "Ilvane")
	lacks(t, body, "Mare is level 6.", "Zaira", "level <b>6", "level <b>7", "/chapters/2", "/chapters/3")
}

func TestHomePage(t *testing.T) {
	web := site(t, 4)
	page := get(t, web+"/3", 200)
	page = page[strings.Index(page, "<h1>"):]
	// Names in a sentence are links, so the sentences are read without them.
	text := regexp.MustCompile(`</?a\b[^>]*>`).ReplaceAllString(page, "")
	contains(t, text, "New name: ", "Maren reaches level 7.")
	contains(t, page, `data-kind="item"`, `data-level="7"`)
	lacks(t, text, "Maren reaches level 12.", "Ilvane", "Tobben guesses", "level 99", "for now", "Maren strikes back.")
	cast := page[strings.Index(page, `class="cast-list"`):strings.Index(page, `class="doors"`)]
	if maren, zaira := strings.Index(cast, ">Maren</a>"), strings.Index(cast, ">Zaira</a>"); maren < 0 || zaira < maren {
		t.Errorf("the cast does not name Maren before Zaira:\n%s", cast)
	}
	held := page[strings.Index(page, `data-kind="item"`):]
	contains(t, held[:strings.Index(held, "</li>")], `href="/3/armory"`, "Ember Hammer")
	contains(t, get(t, web+"/20", 200), "Nothing changed in these chapters.")
}

func TestComparePage(t *testing.T) {
	web := site(t, 4)
	maren := find(t, web, "3", "Maren")
	zaira := find(t, web, "3", "Zaira")
	id := func(path string) string { return path[strings.LastIndex(path, "/")+1:] }
	contains(t, get(t, web+maren, 200), `href="/3/compare?a=`+id(maren)+`"`)

	page := get(t, web+"/3/compare?a="+id(maren)+"&b="+id(zaira), 200)
	page = page[strings.Index(page, "<h1>"):]
	contains(t, page, ">Maren</a>", ">Zaira</a>", "Zaira wins.", `<th scope="row">level`, "<b>7</b>", "not stated", "Ember Hammer")
	lacks(t, page, "Maren strikes back.", "level 12", "<b>12</b>", "Ilvane")

	picker := get(t, web+"/3/compare?a="+id(maren), 200)
	contains(t, picker, `name="bn"`, `name="a" value="`+id(maren)+`"`)
	lacks(t, picker, "Zaira wins.")
	get(t, web+"/3/compare?a="+id(maren)+"&b=999", 404)
	get(t, web+"/3/compare?a=x", 404)
}

func TestLookup(t *testing.T) {
	web := site(t, 4)
	maren := find(t, web, "2", "Maren")
	for _, q := range []string{"maren", "Red+Captain", "M%C3%A1ren"} {
		if got := read(t, web+"/2/entities?q="+q, 2, 303); got != maren {
			t.Errorf("%s: got %s, want %s", q, got, maren)
		}
	}
	// Once an entity has an alias as its name, the name leads to that one.
	if got, want := read(t, web+"/3/entities?q=red+captain", 3, 303), find(t, web, "3", "Red Captain"); got != want {
		t.Errorf("got %s, want %s", got, want)
	}

	// Before a search the kinds stand for what they hold.
	page := get(t, web+"/3/entities", 200)
	contains(t, page, `<ul class="doors kinds">`, `href="/3/entities?kind=item"`)
	lacks(t, page, `<table class="roll">`, "No name matches.")

	page = get(t, web+"/3/entities?q=ham+emb", 200)
	contains(t, page, `value="ham emb"`, `">Ember Hammer</a>`, "1 match")
	lacks(t, page, `">Zaira</a>`, `<ul class="doors kinds">`)
	contains(t, get(t, web+"/3/entities?q=nobody", 200), "No name matches.")
	page = get(t, web+"/3/entities?kind=item", 200)
	contains(t, page, `data-kind="item" aria-pressed="true"`, `">Ember Hammer</a>`)
	lacks(t, page, `id="kind-character"`)
	// The rows of a search that has one answer can still be asked for.
	contains(t, get(t, web+"/3/entities?q=zaira&rows=1", 200), `">Zaira</a>`)

	index := get(t, web+"/1/index.json", 200)
	var entries []indexEntry
	if err := json.Unmarshal([]byte(index), &entries); err != nil {
		t.Fatal(err)
	}
	var all []string
	for _, e := range entries {
		all = append(all, e.Name)
		if e.ID == 0 || e.Kind == "" || e.Aliases == nil || e.Chapters != 1 {
			t.Errorf("incomplete entry: %+v", e)
		}
	}
	slices.Sort(all)
	if !slices.Equal(all, []string{"Ember Hammer", "Maren"}) {
		t.Errorf("the index of chapter 1 holds %q", all)
	}
}
