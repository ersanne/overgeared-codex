package companion

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"overgeared-codex/internal/names"
	"overgeared-codex/internal/novel"
	"overgeared-codex/internal/store"
)

// saga has four chapters: Osric joins the Lanterns and leads them, loses to
// Pell, dies and comes back, and only the last chapter names Quillon.
func saga() []novel.Extraction {
	link := func(kind, subject, object, change, label string) novel.CheckedEvent {
		e := event(kind, subject, object, subject+" and "+object+".")
		e.Change, e.Label = change, label
		return e
	}
	state := func(subject, label string) novel.CheckedEvent {
		e := event("status", subject, "", subject+" is "+label+".")
		e.Label = label
		return e
	}
	fight := func(subject, object, outcome string) novel.CheckedEvent {
		return event("combat", subject, object, subject+" meets "+object+".", novel.Value{Attribute: "outcome", Value: outcome, Kind: novel.Absolute})
	}
	rated := func(item, rating string) novel.CheckedEvent {
		return event("lore", item, "", item+" is rated.", novel.Value{Attribute: "rating", Value: rating, Kind: novel.Absolute})
	}
	lanterns := entity("Lanterns", "faction")
	return []novel.Extraction{
		{Chapter: 1, Entities: []novel.CheckedEntity{entity("Osric", "character"), entity("Pell", "character"), lanterns, entity("Salt Cloak", "item")},
			Events: []novel.CheckedEvent{level("Osric", "5", "Osric reaches 5."), link("affiliation", "Osric", "Lanterns", "gains", "leader"),
				link("affiliation", "Pell", "Lanterns", "gains", "member"), rated("Salt Cloak", "epic"), link("item", "Pell", "Salt Cloak", "has", "")}},
		{Chapter: 2, Entities: []novel.CheckedEntity{entity("Osric", "character"), entity("Pell", "character"), entity("Harl", "character"), entity("Tin Lantern", "item")},
			Events: []novel.CheckedEvent{fight("Osric", "Pell", "lost"), fight("Pell", "Osric", "won"), state("Osric", "dead"), rated("Tin Lantern", "legendary"),
				link("affiliation", "Osric", "Pell", "has", "rival"), link("affiliation", "Harl", "Osric", "has", "brother"), level("Pell", "9", "Pell reaches 9.")}},
		{Chapter: 3, Entities: []novel.CheckedEntity{entity("Osric", "character")}, Events: []novel.CheckedEvent{state("Osric", "revived")}},
		{Chapter: 4, Entities: []novel.CheckedEntity{entity("Quillon", "character"), entity("Osric", "character"), entity("Night Court", "faction"), entity("Moon Blade", "item")},
			Events: []novel.CheckedEvent{fight("Quillon", "Osric", "won"), link("affiliation", "Quillon", "Night Court", "gains", "member"),
				rated("Moon Blade", "myth"), level("Quillon", "70", "Quillon reaches 70.")}},
	}
}

func serveSaga(t *testing.T) string {
	t.Helper()
	s, err := store.Create(t.Context(), filepath.Join(t.TempDir(), "codex.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.Build(t.Context(), store.Origin{}, saga()); err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer((&Server{Source: s}).Handler())
	t.Cleanup(web.Close)
	return web.URL
}

// after returns the page from a mark on, and fails without it.
func after(t *testing.T, page, mark string) string {
	t.Helper()
	_, rest, ok := strings.Cut(page, mark)
	if !ok {
		t.Fatalf("the page does not hold %q", mark)
	}
	return rest
}

func inOrder(t *testing.T, page string, want ...string) {
	t.Helper()
	for _, s := range want {
		page = after(t, page, s)
	}
}

func TestBoardsKeepToTheChapter(t *testing.T) {
	web := serveSaga(t)
	for _, page := range []string{"", "/characters", "/characters?sort=level&all=1", "/factions", "/places", "/armory", "/armory?rating=myth", "/chronicle", "/chronicle?show=fights", "/chronicle?show=all", "/chronicle?show=records", "/chronicle?before=99", "/entities", "/chapters/2"} {
		body := read(t, web+"/3"+page, 4, 200)
		main := after(t, body, "<main")
		lacks(t, main, "Quillon", "Night Court", "Moon Blade")
		lacks(t, read(t, web+"/4"+page, 3, 403), "Quillon", "Night Court", "Moon Blade")
	}
}

func TestCharactersPage(t *testing.T) {
	web := serveSaga(t)
	most := after(t, get(t, web+"/4/characters", 200), "data-rows")
	inOrder(t, most, ">Osric</span>", ">Pell</span>", ">Quillon</span>")
	inOrder(t, after(t, get(t, web+"/4/characters?sort=level", 200), "data-rows"), ">Quillon</span>", ">Pell</span>", ">Osric</span>")
	inOrder(t, after(t, get(t, web+"/4/characters?sort=new", 200), "data-rows"), ">Quillon</span>", ">Osric</span>")

	page := get(t, web+"/4/characters", 200)
	side := regexp.MustCompile(`href="(/4/characters\?faction=\d+)"><span>Lanterns`).FindStringSubmatch(page)
	if side == nil {
		t.Fatal("the page does not offer the faction")
	}
	members := after(t, get(t, web+side[1], 200), "data-rows")
	contains(t, members, ">Osric</span>", ">Pell</span>", "leader of")
	lacks(t, members[:strings.Index(members, "data-pane")], "Quillon")

	// Osric is dead after the second chapter and no longer after the third.
	contains(t, get(t, web+"/2/characters", 200), "dead as of ch. 2")
	lacks(t, get(t, web+"/3/characters", 200), "dead as of")
}

func TestFactionsPage(t *testing.T) {
	page := get(t, serveSaga(t)+"/2/factions", 200)
	inOrder(t, page, "data-rows", ">Lanterns</span>", "2 people", "data-pane", ">Lanterns</a>", "<dt>People named</dt><dd>2</dd>", "<dt>Highest level, ", "<dd>9</dd>",
		`rank leads"`, ">Osric</a>", ">Pell</a>")
	contains(t, page, "dead as of ch. 2")
}

// A row of a list is in the address, and what it names is beside the list.
func TestTheRowInTheAddressShowsBesideTheList(t *testing.T) {
	web := serveSaga(t)
	for list, name := range map[string]string{"/characters": "Pell", "/characters?sort=new": "Pell", "/armory": "Tin Lantern", "/armory?rating=epic": "Salt Cloak", "/factions": "Night Court"} {
		path := find(t, web, "4", name)
		join := "?"
		if strings.Contains(list, "?") {
			join = "&"
		}
		page := get(t, web+"/4"+list+join+"of="+path[strings.LastIndex(path, "/")+1:], 200)
		contains(t, page, ` opened" data-board`)
		pane := after(t, page, "data-pane")
		contains(t, pane, `<a href="`+path+`" data-page>`+name+"</a>", ">All about "+name+"</a>")
	}
	lacks(t, get(t, web+"/4/characters", 200), " opened")
	// Nobody of a later chapter shows, and the list is as if nothing was asked.
	path := find(t, web, "4", "Quillon")
	lacks(t, after(t, read(t, web+"/3/characters?of="+path[strings.LastIndex(path, "/")+1:], 4, 200), "<main"), "Quillon", " opened")
}

func TestArmoryPage(t *testing.T) {
	web := serveSaga(t)
	inOrder(t, get(t, web+"/4/armory", 200), ">Moon Blade</span>", ">Tin Lantern</span>", ">Salt Cloak</span>", "<small>Pell</small>", "data-pane", ">All about Moon Blade</a>")
	lantern := find(t, web, "4", "Tin Lantern")
	contains(t, get(t, web+"/4/armory?of="+lantern[strings.LastIndex(lantern, "/")+1:], 200), "Nobody is said to have it.")
	epic := get(t, web+"/4/armory?rating=epic", 200)
	inOrder(t, epic, `class="rarity-epic" aria-current="true"`, "data-rows", ">Salt Cloak</span>")
	lacks(t, epic, ">Tin Lantern</span>")
	contains(t, get(t, web+"/4/armory?rating=epic&holder=999999", 200), "No item fits all filters.")
}

func TestChroniclePage(t *testing.T) {
	web := serveSaga(t)
	main := after(t, get(t, web+"/4/chronicle", 200), `id="entries"`)
	inOrder(t, main, ">Chapter 4</a>", ">Chapter 3</a>", ">Chapter 2</a>", ">Chapter 1</a>")
	lacks(t, main, "Fight records")
	all := after(t, get(t, web+"/4/chronicle?show=all", 200), `id="entries"`)
	inOrder(t, all, ">Chapter 4</a>", ">Chapter 3</a>", ">Chapter 2</a>", ">Chapter 1</a>")

	// Both sides of one fight are told, and it counts once.
	fights := get(t, web+"/2/chronicle?show=fights", 200)
	if n := strings.Count(fights, `class="entry fights`); n != 1 {
		t.Errorf("got %d fights, want 1", n)
	}
	inOrder(t, after(t, get(t, web+"/2/chronicle?show=records", 200), "Who won how often"), ">Pell</a>", `number">1</td>`, "<td>0</td>", ">Osric</a>", `number">0</td>`, "<td>1</td>")

	deaths := after(t, get(t, web+"/4/chronicle?show=deaths", 200), `id="entries"`)
	contains(t, deaths, "revived", "dead")
	lacks(t, deaths, "Night Court")

	path := find(t, web, "4", "Pell")
	own := get(t, web+"/4/chronicle?who="+path[strings.LastIndex(path, "/")+1:], 200)
	contains(t, own, "Only what Pell takes part in.")
	contains(t, get(t, web+path[:strings.Index(path, "/entities")]+"/chronicle?show=records&who="+path[strings.LastIndex(path, "/")+1:], 200), "Against whom", ">Osric</a>")
	lacks(t, after(t, own, `id="entries"`), "Quillon")
}

func TestTiesOfAnEntity(t *testing.T) {
	web := serveSaga(t)
	osric := web + find(t, web, "3", "Osric")
	contains(t, get(t, osric, 200), "<b>0</b> won, <b>1</b> lost", "Lanterns")
	contains(t, get(t, osric+"?show=ties", 200), `aria-label="Ties of Osric"`, "enemies and rivals", "family", "allegiance", "Lanterns")
	lacks(t, get(t, web+find(t, web, "1", "Osric")+"?show=ties", 200), "enemies and rivals")
}

func TestRarerNamesFold(t *testing.T) {
	e := entity("Osric", "character", "Ab", "Bc", "Cd", "De", "Ef", "Fg", "Gh", "Hi", "Ij", "Jk")
	s, err := store.Create(t.Context(), filepath.Join(t.TempDir(), "codex.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Build(t.Context(), store.Origin{}, []novel.Extraction{{Chapter: 1, Entities: []novel.CheckedEntity{e}}}); err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer((&Server{Source: s}).Handler())
	defer web.Close()
	page := get(t, web.URL+find(t, web.URL, "1", "Osric"), 200)
	contains(t, page, "<summary>7 more names</summary>")
	for _, name := range e.Aliases {
		if n := strings.Count(page, "<b>"+name+"</b>"); n != 1 {
			t.Errorf("%s is on the page %d times, want 1", name, n)
		}
	}
}

func TestFollowing(t *testing.T) {
	web := serveSaga(t)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(web)
	jar.SetCookies(u, []*http.Cookie{{Name: "bookmark", Value: "4"}})
	c := &http.Client{Jar: jar}
	id := func(name string) string {
		path := find(t, web, "4", name)
		return path[strings.LastIndex(path, "/")+1:]
	}
	submit := func(site, view, who, off string) (int, string) {
		t.Helper()
		form := url.Values{"view": {view}, "page": {"/characters"}, "who": {who}, "off": {off}}
		r, _ := http.NewRequest(http.MethodPost, web+"/follow", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Sec-Fetch-Site", site)
		res, err := c.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		return res.StatusCode, string(body)
	}

	const chosen = "The timeline shows whom you chose."
	if code, _ := submit("cross-site", "4", id("Pell"), ""); code != http.StatusForbidden {
		t.Errorf("a form of another site: got status %d, want 403", code)
	}
	if code, page := submit("same-origin", "4", id("Osric"), ""); code != http.StatusOK || !strings.Contains(page, chosen) {
		t.Errorf("got status %d and no sign of the choice", code)
	}
	// Quillon is not there yet in the third chapter, and stays followed.
	submit("same-origin", "4", id("Quillon"), "")
	_, page := submit("same-origin", "3", id("Pell"), "")
	lacks(t, after(t, page, "<h1"), "Quillon")
	_, page = submit("same-origin", "4", "no number", "1")
	if strings.Contains(page, chosen) {
		t.Error("the choice stays after taking it back")
	}
	for _, name := range []string{"Osric", "Quillon"} {
		submit("same-origin", "4", id(name), "")
	}
	submit("same-origin", "3", id("Pell"), "")
	_, page = submit("same-origin", "4", id("Osric"), "1")
	if n := strings.Count(page, `data-live title="on the timeline"></span>`); n != 2 {
		t.Errorf("%d characters are followed, want Quillon and Pell", n)
	}
}

// The page to choose from knows the chapters up to the bookmark, as the
// timeline does, and nobody after it.
func TestChoosingWhomToFollow(t *testing.T) {
	web := serveSaga(t)
	people := func(bookmarked int, address string) string {
		return after(t, read(t, web+address, bookmarked, http.StatusOK), "<h1")
	}
	page := people(3, "/3/follow?back=/characters")
	contains(t, page, "Osric", "Pell", `name="page" value="/characters"`)
	lacks(t, page, "Quillon", "Harl")
	contains(t, people(4, "/3/follow"), "Quillon")
	contains(t, people(4, "/4/follow?back=x%22"), `name="page" value=""`)

	choose := func(fields string) string {
		t.Helper()
		r, _ := http.NewRequest(http.MethodPost, web+"/follow", strings.NewReader("view=4&"+fields))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.AddCookie(&http.Cookie{Name: "bookmark", Value: "4"})
		r.AddCookie(&http.Cookie{Name: "follow", Value: "10002.10001"})
		w := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		res, err := w.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		for _, c := range res.Cookies() {
			return c.Value
		}
		return "no cookie"
	}
	for fields, want := range map[string]string{
		// Whoever was followed keeps the place, whatever the order of the form.
		"set=1&who=40001&who=10001&who=10002": "10002.10001.40001",
		"set=1&who=10001":                     "10001",
		"set=1":                               "",
		"set=1&who=10001&by=level":            "40001.10002.10001",
		"set=1&who=10001&by=presence":         "",
	} {
		if got := choose(fields); got != want {
			t.Errorf("%s: follows %q, want %q", fields, got, want)
		}
	}
}

// A look back at a fight that was told before is no other fight.
func TestRecordsCountAFightOnce(t *testing.T) {
	fight := func(time, outcome string) novel.CheckedEvent {
		e := event("combat", "Osric", "Pell", "Osric meets Pell.", novel.Value{Attribute: "outcome", Value: outcome, Kind: novel.Absolute})
		e.Time = time
		return e
	}
	v := loaded(t, []novel.Extraction{chapter(1, fight("now", "won")), chapter(2, fight("past", "won")), chapter(3, fight("past", "lost")), chapter(4, fight("past", "lost")), chapter(5, fight("now", "won"))})
	r := records(v.entries())
	if len(r) != 2 || r[0].Won != 2 || r[0].Lost != 1 {
		t.Errorf("got %+v, want 2 won and 1 lost", r)
	}
	if n := len(v.entries()); n != 5 {
		t.Errorf("the chronicle has %d entries, want 5", n)
	}
}

// What somebody was before they left says nothing about what they are after
// they came back.
func TestPlacesEndWithTheTie(t *testing.T) {
	tie := func(change, label string) novel.CheckedEvent {
		e := event("affiliation", "Osric", "Lanterns", "Osric and the Lanterns.")
		e.Change, e.Label = change, label
		return e
	}
	var chapters []novel.Extraction
	passing := tie("has", "leader")
	passing.Temporary = "Mask"
	for i, e := range []novel.CheckedEvent{tie("has", "leader"), tie("has", "leader"), tie("loses", ""), tie("gains", "member"), passing} {
		x := chapter(i+1, e)
		x.Entities = append(x.Entities, entity("Lanterns", "faction"))
		chapters = append(chapters, x)
	}
	v := loaded(t, chapters)
	for i, e := range v.entities {
		if e.Name == "Osric" {
			for _, place := range v.places(i, true) {
				if place != "member" {
					t.Errorf("got %q, want member", place)
				}
			}
		}
	}
}

// The holder in the armory is the one stated last, also within a chapter.
func TestHolderIsTheOneStatedLast(t *testing.T) {
	has := func(who string) novel.CheckedEvent {
		e := event("item", who, "Tin Lantern", who+" has the lantern.")
		e.Change = "has"
		return e
	}
	v := loaded(t, []novel.Extraction{chapter(1, has("Osric")), chapter(2, has("Osric"), has("Pell"))})
	for i, e := range v.entities {
		if e.Name == "Tin Lantern" {
			if item := v.item(i); item.Holder.Text != "Pell" || item.Others != 1 {
				t.Errorf("got %q and %d more, want Pell and 1", item.Holder.Text, item.Others)
			}
		}
	}
}

// An address can come from a chapter in which two names were still apart.
func TestPickedFollowsTheName(t *testing.T) {
	same := names.Decision{Pair: names.NewPair(names.Of("Osric", "character"), names.Of("Pell", "character")), Verdict: names.Same, From: 2, By: names.ByPerson}
	v := loaded(t, []novel.Extraction{chapter(1), chapter(2)}, same)
	for _, l := range v.listed {
		if l.Name == "Osric" || l.Name == "Pell" {
			if got, want := v.picked(formatID(l.ID)), v.entities[v.owner[l.ID]].Mentions[0]; got != want {
				t.Errorf("%s: got %d, want %d", l.Name, got, want)
			}
		}
	}
}

func TestParseFollowed(t *testing.T) {
	got := parseFollowed([]string{"1", "2", "x", "-3", "2", "4", "5", "6", "7"})
	if want := []int64{2, 4, 5, 6, 7}; len(got) != len(want) || got[0] != want[0] || got[4] != want[4] {
		t.Errorf("got %v, want %v", got, want)
	}
}

// Whoever is in events after a chapter called them dead is not shown as dead,
// and nothing says how they came back.
func TestADeathIsPastOnceEventsGoOn(t *testing.T) {
	people := []novel.CheckedEntity{entity("Osric", "character"), entity("Pell", "character"), entity("Wat", "character")}
	dies := func(name string) novel.CheckedEvent {
		e := event("status", name, "", name+" dies.")
		e.Label = "dead"
		return e
	}
	named := binds("class", "Pell", "Warden", "has", "")
	v := loaded(t, []novel.Extraction{
		in(1, people, dies("Osric"), dies("Pell"), dies("Wat")),
		in(2, people, level("Osric", "9", "Osric is level 9."), named),
		in(3, people, binds("item", "Wat", "Salt Cloak", "gains", "")),
	})
	for _, c := range []struct {
		name       string
		dead, acts int
	}{{"Osric", 1, 2}, {"Pell", 1, 0}, {"Wat", 1, 3}} {
		f := v.fate(entityNamed(t, v, c.name))
		if f.Dead != c.dead || f.Acts != c.acts || f.Gone() != (c.acts == 0) {
			t.Errorf("%s: got dead in %d, in events in %d, gone %t", c.name, f.Dead, f.Acts, f.Gone())
		}
	}
}

func TestIntroductionsUseTheArticleOfTheChapters(t *testing.T) {
	listed := func(name, about string) novel.CheckedEntity {
		e := entity(name, "character")
		e.Description = about
		return e
	}
	v := loaded(t, []novel.Extraction{in(1, []novel.CheckedEntity{
		listed("Osric", "A member of Lanterns, who sings."), listed("Pell", "A friend of the Lanterns captain."),
		listed("Wat", "A cook of the Salt Guild."), listed("Quenby", "Leads the salt guild and its ships."),
	})})
	if got := v.article("Lanterns"); got != "" {
		t.Errorf("Lanterns: got %q", got)
	}
	if got := v.article("Salt Guild"); got != "the " {
		t.Errorf("Salt Guild: got %q", got)
	}
}
