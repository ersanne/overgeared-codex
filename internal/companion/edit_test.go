package companion

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"overgeared-codex/internal/corpus"
	"overgeared-codex/internal/jsonfile"
	"overgeared-codex/internal/library"
	"overgeared-codex/internal/store"
)

// editable serves the story with the edit mode, to a reader of chapter 3.
func editable(t *testing.T) (string, *http.Client) {
	t.Helper()
	dir := t.TempDir()
	origin := store.Origin{Results: filepath.Join(dir, "results"), Corrections: filepath.Join(dir, "corrections")}
	var numbers []int
	for _, x := range story() {
		if err := jsonfile.Write(corpus.Path(origin.Results, x.Chapter), x); err != nil {
			t.Fatal(err)
		}
		numbers = append(numbers, x.Chapter)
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
	web := httptest.NewServer((&Server{Source: l, Editor: l}).Handler())
	t.Cleanup(web.Close)
	return web.URL, reader(t, web.URL, 3)
}

// submit sends a form and returns the page that follows.
func submit(t *testing.T, c *http.Client, address string, fields url.Values) (string, *http.Response) {
	t.Helper()
	res, err := c.PostForm(address, fields)
	if err != nil {
		t.Fatal(err)
	}
	return body(t, res), res
}

func eventForm(changes map[string]string) url.Values {
	form := url.Values{"type": {"stat"}, "subject": {"Maren"}, "change": {"none"}, "source": {"system"}, "time": {"now"},
		"summary": {"Maren reaches level 41."}, "evidence": {"[Level 41]"}, "attribute": {"level", ""}, "value": {"41", ""}, "kind": {"absolute", "absolute"}}
	for field, value := range changes {
		form.Set(field, value)
	}
	return form
}

func TestCorrectEvent(t *testing.T) {
	site, c := editable(t)
	page, _ := open(t, c, site+"/3/chapters/1")
	contains(t, page, "Maren reaches level 4.", `/3/edit/event?id=10001`, "Add an event")

	form, _ := open(t, c, site+"/3/edit/event?id=10001")
	contains(t, form, `value="Maren"`, `value="level"`, "Maren reaches level 4.")

	page, res := submit(t, c, site+"/3/edit/event?id=10001", eventForm(nil))
	if got := res.Request.URL.String(); !strings.HasSuffix(got, "/3/chapters/1#event-10001") && !strings.HasSuffix(got, "/3/chapters/1") {
		t.Errorf("after the correction the page is %s", got)
	}
	contains(t, page, "Maren reaches level 41.", "corrected")
	lacks(t, page, "Maren reaches level 4.")

	// What the form cannot take, it gives back.
	page, _ = submit(t, c, site+"/3/edit/event?id=10001", eventForm(map[string]string{"subject": "Quillon", "summary": "Kept words."}))
	contains(t, page, "does not list", "Kept words.")
	page, _ = submit(t, c, site+"/3/edit/event?id=10001", eventForm(map[string]string{"type": "gossip"}))
	contains(t, page, "is none of")

	submit(t, c, site+"/3/edit/event?chapter=2", eventForm(map[string]string{"summary": "Maren drinks tea."}))
	page, _ = open(t, c, site+"/3/chapters/2")
	contains(t, page, "Maren drinks tea.")

	page, _ = open(t, c, site+"/3/corrections")
	contains(t, page, "Maren reaches level 4.", "Maren drinks tea.")
	submit(t, c, site+"/3/corrections", url.Values{"chapter": {"1"}, "of": {"event"}, "number": {"0"}})
	page, _ = open(t, c, site+"/3/chapters/1")
	contains(t, page, "Maren reaches level 4.")

	page, _ = submit(t, c, site+"/3/edit/event?id=10001", url.Values{"do": {"remove"}})
	lacks(t, page, "Maren reaches level 4.")
}

func TestFileANameUnderAnother(t *testing.T) {
	site, c := editable(t)
	form := url.Values{"name": {"the masked knight"}, "kind": {"character"}, "description": {"A stranger."}, "is": {"Zaira"}, "is_kind": {"character"}}
	submit(t, c, site+"/3/edit/entity?id=10003", form)
	page, _ := open(t, c, site+"/3/chapters/1")
	contains(t, page, "the masked knight", "= Zaira")

	page, _ = submit(t, c, site+"/3/edit/entity?chapter=1", url.Values{"name": {"Pell"}, "named": {"yes"}, "kind": {"character"}})
	contains(t, page, "Pell")
	page, _ = submit(t, c, site+"/3/edit/entity?chapter=1", url.Values{"name": {"Pell"}, "kind": {"spoon"}})
	contains(t, page, "pick a kind")
}

func TestDecideOnNames(t *testing.T) {
	site, c := editable(t)
	page, _ := open(t, c, site+"/3/entities?kind=character")
	id := regexp.MustCompile(`/3/entities/(\d+)">Mare<`).FindStringSubmatch(page)
	if id == nil {
		t.Fatal("Mare has no page of her own")
	}
	address := site + "/3/edit/names?id=" + id[1]
	page, _ = submit(t, c, address, url.Values{"name": {"Mare (character)"}, "verdict": {"same"}, "other": {"Maren (character)"}, "from": {"3"}})
	contains(t, page, "is <span class=\"name\">Maren", "Forget")
	page, _ = open(t, c, site+"/3/entities?kind=character")
	lacks(t, page, id[0])
	// Before the chapter that reveals it, the two stay apart, and the page
	// does not say that they will not.
	page, _ = open(t, c, site+"/2/entities?kind=character")
	contains(t, page, `">Mare<`)
	page, _ = open(t, c, site+"/2/edit/names?id="+id[1])
	lacks(t, page, "Forget")

	page, _ = submit(t, c, address, url.Values{"name": {"Mare (character)"}, "verdict": {"same"}, "other": {"Ilvane"}})
	contains(t, page, "no chapter that you have read lists")

	forget := regexp.MustCompile(`(?s)name="forget" value="([^"]*)"`)
	page, _ = open(t, c, address)
	found := forget.FindStringSubmatch(page)
	if found == nil {
		t.Fatal("the decision cannot be taken back")
	}
	submit(t, c, address, url.Values{"forget": {strings.ReplaceAll(found[1], "&#10;", "\n")}})
	page, _ = open(t, c, address)
	lacks(t, page, "Forget")
}

func TestCorrectionsKeepToTheBookmark(t *testing.T) {
	site, c := editable(t)
	for _, path := range []string{"/3/edit/event?id=40001", "/3/edit/entity?id=40001", "/3/edit/event?chapter=4", "/3/edit/names?id=40003", "/3/edit/event?id=19999", "/3/edit/narrator?chapter=1"} {
		if _, res := open(t, c, site+path); res.StatusCode != http.StatusNotFound {
			t.Errorf("%s: got status %d, want 404", path, res.StatusCode)
		}
		if _, res := submit(t, c, site+path, eventForm(nil)); res.StatusCode != http.StatusNotFound {
			t.Errorf("a form to %s: got status %d, want 404", path, res.StatusCode)
		}
	}
	if _, res := submit(t, c, site+"/3/corrections", url.Values{"chapter": {"4"}, "of": {"event"}, "number": {"0"}}); res.StatusCode != http.StatusNotFound {
		t.Errorf("undoing past the bookmark: got status %d, want 404", res.StatusCode)
	}
}

func TestCorrectionsComeFromThesePages(t *testing.T) {
	site, c := editable(t)
	r, _ := http.NewRequest(http.MethodPost, site+"/3/edit/event?id=10001", strings.NewReader(eventForm(nil).Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	res, err := c.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Errorf("got status %d for a form of another site, want 403", res.StatusCode)
	}
}

func TestNoCorrectionsWithoutEditor(t *testing.T) {
	web := site(t, 3)
	c := reader(t, web, 3)
	page, _ := open(t, c, web+"/3/chapters/1")
	lacks(t, page, "Correct", "Add an event")
	for _, path := range []string{"/3/edit/event?id=10001", "/3/corrections"} {
		if _, res := submit(t, c, web+path, eventForm(nil)); res.StatusCode < 400 {
			t.Errorf("%s: got status %d", path, res.StatusCode)
		}
	}
}

// reader returns a client that has read up to a chapter, as a browser would.
func reader(t *testing.T, site string, bookmarked int) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	at, _ := url.Parse(site)
	jar.SetCookies(at, []*http.Cookie{{Name: BookmarkCookie, Value: strconv.Itoa(bookmarked)}})
	return &http.Client{Jar: jar}
}

func open(t *testing.T, c *http.Client, address string) (string, *http.Response) {
	t.Helper()
	res, err := c.Get(address)
	if err != nil {
		t.Fatal(err)
	}
	return body(t, res), res
}

func body(t *testing.T, res *http.Response) string {
	t.Helper()
	defer res.Body.Close()
	text, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}
