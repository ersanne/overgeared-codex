package site

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"overgeared-codex/internal/codex"
	"overgeared-codex/internal/companion"
	"overgeared-codex/internal/demo"
	"overgeared-codex/internal/names"
	tale "overgeared-codex/internal/novel"
	"overgeared-codex/internal/store"
)

const chapters = 130

// demoNovel returns a database with the demo novel.
func demoNovel(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.Create(t.Context(), filepath.Join(t.TempDir(), "codex.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.Build(t.Context(), store.Origin{}, demo.Novel(chapters)); err != nil {
		t.Fatal(err)
	}
	if err := s.Decide(t.Context(), demo.Decisions()...); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSortings(t.Context(), demo.Sortings()); err != nil {
		t.Fatal(err)
	}
	return s
}

func files(t *testing.T, s companion.Source, base string) map[string][]byte {
	t.Helper()
	all, err := Files(t.Context(), s, Program{Code: []byte("code"), Starter: []byte("starter")}, Address{Base: base})
	if err != nil {
		t.Fatal(err)
	}
	return all
}

// opened returns the pages of a site as the worker has them for a reader.
func opened(t *testing.T, all map[string][]byte, base string, bookmark int) *Pages {
	t.Helper()
	l, err := Open(all["data/index.json.gz"])
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range l.Missing(bookmark) {
		if err := l.Load(name, all["data/"+name]); err != nil {
			t.Fatal(err)
		}
	}
	return NewPages(l, base)
}

// factual is a source with the facts alone.
type factual struct {
	companion.Source
	facts *codex.Codex
}

func (f factual) Read(_ context.Context, upto int) (*codex.Codex, error) {
	return f.facts.Upto(upto), nil
}

func TestPagesAreThoseOfTheServer(t *testing.T) {
	const bookmark, base = 120, "/codex"
	s := demoNovel(t)
	pages := opened(t, files(t, s, base), base, bookmark)
	c, err := s.Read(t.Context(), chapters)
	if err != nil {
		t.Fatal(err)
	}
	server := (&companion.Server{Source: factual{s, facts(c, chapters)}, Quoteless: true, Fixed: true}).Handler()
	placed := &Pages{Base: base}

	link := regexp.MustCompile(` href="(/\d+[^"#]*)`)
	todo, seen := []string{"/120", "/40/entities", "/120/index.json", "/120/numbers", "/120/numbers.json"}, map[string]bool{}
	for len(todo) > 0 && len(seen) < 250 {
		path := strings.ReplaceAll(todo[0], "&amp;", "&")
		todo = todo[1:]
		if seen[path] {
			continue
		}
		seen[path] = true
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.AddCookie(&http.Cookie{Name: companion.BookmarkCookie, Value: strconv.Itoa(bookmark)})
		w := httptest.NewRecorder()
		server.ServeHTTP(w, r)

		got, err := pages.Get(base+path, false, "", Reader{Bookmark: bookmark})
		if err != nil {
			t.Fatal(err)
		}
		want := w.Body.Bytes()
		if strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") {
			want = placed.placed(want)
		}
		if got.Status != w.Code || !bytes.Equal(got.Body, want) {
			t.Errorf("%s differs from the page of the server", path)
		}
		if left := regexp.MustCompile(` (href|src|action)="/[^"]*"`).FindAll(got.Body, -1); left != nil {
			for _, address := range left {
				if !bytes.Contains(address, []byte(`="/codex/`)) {
					t.Errorf("%s leads out of the site: %s", path, address)
				}
			}
		}
		for _, m := range link.FindAllSubmatch(w.Body.Bytes(), -1) {
			todo = append(todo, string(m[1]))
		}
	}
	if len(seen) < 100 {
		t.Errorf("only %d pages compared", len(seen))
	}
}

func TestBookmark(t *testing.T) {
	const base = "/codex"
	all := files(t, demoNovel(t), base)
	pages := opened(t, all, base, 0)

	get := func(address string, post bool, form string, bookmark int) Answer {
		t.Helper()
		a, err := pages.Get(address, post, form, Reader{Bookmark: bookmark})
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	if a := get("/codex/", false, "", 0); a.Status != http.StatusOK || !bytes.Contains(a.Body, []byte("Where are you in the novel?")) {
		t.Errorf("a new reader gets status %d", a.Status)
	}
	a := get("/codex/bookmark", true, "chapter=90&page=/entities", 0)
	if a.Reader.Bookmark != 90 || a.Header.Get("Location") != "/codex/90/entities" || a.Header.Get("Set-Cookie") != "" {
		t.Errorf("got bookmark %d and %v", a.Reader.Bookmark, a.Header)
	}
	// The parts after the bookmark are not even loaded.
	if got := pages.Missing(90); len(got) != 1 || got[0] != "chapters-0001.json.gz" {
		t.Errorf("a reader of chapter 90 loads %q", got)
	}
	if err := pages.Load("chapters-0101.json.gz", all["data/chapters-0101.json.gz"]); err == nil {
		t.Error("a part was loaded before the one before it")
	}
	if a := get("/codex/90", false, "", 90); a.Status != http.StatusInternalServerError {
		t.Errorf("without its part a page has status %d", a.Status)
	}
	for _, name := range pages.Missing(90) {
		if err := pages.Load(name, all["data/"+name]); err != nil {
			t.Fatal(err)
		}
	}
	if a := get("/codex/90", false, "", 90); a.Status != http.StatusOK {
		t.Errorf("got status %d", a.Status)
	}
	if a := get("/codex/91", false, "", 90); a.Status != http.StatusForbidden {
		t.Errorf("a chapter after the bookmark has status %d", a.Status)
	}
}

func TestFilesHoldNoSentences(t *testing.T) {
	s := demoNovel(t)
	all := files(t, s, "")
	c, err := s.Read(t.Context(), chapters)
	if err != nil {
		t.Fatal(err)
	}
	var text strings.Builder
	for name, content := range all {
		if strings.HasPrefix(name, "data/chapters") || name == "data/index.json.gz" {
			var v any
			if err := unpack(content, &v); err != nil {
				t.Fatal(err)
			}
			collect(&text, v)
		}
	}
	quotes := 0
	for _, e := range c.Events {
		if len(e.Summary) >= 20 && strings.Contains(text.String(), e.Summary) {
			t.Errorf("the site holds the sentence of event %d", e.ID)
		}
		if len(e.Evidence) < 20 {
			continue
		}
		quotes++
		if strings.Contains(text.String(), e.Evidence) {
			t.Errorf("the site holds the quote of event %d", e.ID)
		}
	}
	if quotes == 0 {
		t.Error("the novel has no quotes to look for")
	}
	for _, d := range c.Decisions {
		if d.Reason != "" && strings.Contains(text.String(), d.Reason) {
			t.Error("the site holds the reason of a decision")
		}
	}
}

// collect writes all texts in v.
func collect(b *strings.Builder, v any) {
	switch v := v.(type) {
	case string:
		b.WriteString(v + "\n")
	case []any:
		for _, item := range v {
			collect(b, item)
		}
	case map[string]any:
		for _, item := range v {
			collect(b, item)
		}
	}
}

// The files that are published up to a chapter know nothing of later ones.
func TestDataUpTo(t *testing.T) {
	const last = 60
	s := demoNovel(t)
	full, err := s.Read(t.Context(), last)
	if err != nil {
		t.Fatal(err)
	}
	var people []names.Name
	for _, l := range full.Listed {
		if id := names.Of(l.Name, l.Kind); l.Named && l.Kind == "character" && !slices.Contains(people, id) {
			people = append(people, id)
		}
	}
	late := names.Decision{Pair: names.NewPair(people[0], names.Of("Somebody Later", "character")), Verdict: names.Different, By: names.ByPerson, Reason: "a passage", Seen: 70}
	early := names.Decision{Pair: names.NewPair(people[0], people[1]), Verdict: names.Different, By: names.ByPerson, Reason: "a passage", Seen: 70}
	if err := s.Decide(t.Context(), late, early); err != nil {
		t.Fatal(err)
	}
	monster := names.Filing{Name: people[0], Kind: "monster"}
	for _, f := range []names.Filing{monster, {Name: names.Of("Somebody Later", "character"), Kind: "monster"}} {
		if err := s.SetKind(t.Context(), f); err != nil {
			t.Fatal(err)
		}
	}
	files, err := Data(t.Context(), s, last)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := WriteData(dir, files); err != nil {
		t.Fatal(err)
	}
	l, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	chapters, _ := l.Chapters(t.Context())
	if n := chapters[len(chapters)-1]; n > last {
		t.Errorf("chapter %d is in the files", n)
	}
	c, err := l.Read(t.Context(), chapters[len(chapters)-1])
	if err != nil {
		t.Fatal(err)
	}
	want := early
	want.Reason, want.Seen = "", 0
	if !slices.Contains(c.Decisions, want) {
		t.Errorf("a decision about known names is missing from %+v", c.Decisions)
	}
	for _, d := range c.Decisions {
		if d.Pair == late.Pair || d.From > last {
			t.Errorf("the files hold the decision %+v", d)
		}
	}
	if len(c.Kinds) != 1 || c.Kinds[0] != monster {
		t.Errorf("got the kinds %+v, want only %+v", c.Kinds, monster)
	}
	kept := facts(full, last)
	// Sorts and races go along for the names and chapters that are published.
	var sortings []names.Sorting
	for _, o := range demo.Sortings() {
		if names.IsLink(o.Field) && !slices.ContainsFunc(full.Listed, func(l codex.Listed) bool {
			return l.Chapter <= last && names.Of(l.Name, "place").Key == names.Of(o.Value, "place").Key
		}) {
			continue
		}
		if o.From <= last && slices.ContainsFunc(full.Listed, func(l codex.Listed) bool { return names.Of(l.Name, l.Kind) == o.Name }) {
			sortings = append(sortings, o)
		}
	}
	if len(sortings) == 0 || !slices.Equal(c.Sortings, sortings) {
		t.Errorf("got the sortings %+v, want %+v", c.Sortings, sortings)
	}
	if len(c.Events) != len(kept.Events) || len(c.Listed) != len(kept.Listed) {
		t.Errorf("got %d events and %d names, want %d and %d", len(c.Events), len(c.Listed), len(kept.Events), len(kept.Listed))
	}
}

// Whom the timeline follows is kept with the bookmark.
func TestFollow(t *testing.T) {
	pages := opened(t, files(t, demoNovel(t), "/codex"), "/codex", 90)
	reader := Reader{Bookmark: 90}
	a, err := pages.Get("/codex/follow", true, "view=90&page=/characters&who=10001&off=1", reader)
	if err != nil {
		t.Fatal(err)
	}
	if a.Reader.Bookmark != 90 || a.Reader.Follow == "" || strings.Contains(a.Reader.Follow, "10001") || a.Header.Get("Location") != "/codex/90/characters" {
		t.Errorf("got %+v and %v", a.Reader, a.Header)
	}
	if a, err = pages.Get("/codex/follow", true, "view=90&page=/characters", a.Reader); err != nil || a.Reader != reader {
		t.Errorf("got %+v, %v", a.Reader, err)
	}
}

// A person can give somebody a name that only later chapters use.
func TestSplitHidesLaterNames(t *testing.T) {
	listed := func(chapter int, name, is string) codex.Listed {
		return codex.Listed{ID: int64(chapter)*10_000 + 1, Chapter: chapter, Entity: tale.Entity{Name: name, Named: true, Kind: "character"}, Is: is}
	}
	c := &codex.Codex{Listed: []codex.Listed{listed(1, "the hood", "Vess Orrin"), listed(2, "the guard", "Guard (1)"), listed(3, "Vess Orrin", "")},
		Narrators: map[int]names.Name{1: names.Of("Vess Orrin", "character"), 2: names.Of("the guard", "character")}}
	index, parts, err := Split([]int{1, 2}, c)
	if err != nil {
		t.Fatal(err)
	}
	var part partContent
	if err := unpack(parts["chapters-0001.json.gz"], &part); err != nil {
		t.Fatal(err)
	}
	if len(part.Listed) != 2 || part.Listed[0].Is != "" || part.Listed[1].Is != "Guard (1)" || len(index.Narrators) != 1 {
		t.Errorf("got %+v and %v", part.Listed, index.Narrators)
	}
	if c.Listed[0].Is == "" {
		t.Error("the codex itself was changed")
	}
}

// What a search engine or a preview of a link reads is on the first page, and
// the page that the host sends for every other address stays out of an index.
func TestFirstPageIsFound(t *testing.T) {
	s := demoNovel(t)
	program := Program{Code: []byte("code"), Starter: []byte("starter")}
	all, err := Files(t.Context(), s, program, Address{Host: "https://example.org"})
	if err != nil {
		t.Fatal(err)
	}
	first, missing := string(all["index.html"]), string(all["404.html"])
	for _, want := range []string{
		`<meta name="description" content="`,
		`<link rel="canonical" href="https://example.org/">`,
		`<meta property="og:url" content="https://example.org/">`,
		`<meta property="og:image" content="https://example.org/card.png">`,
		`"url":"https://example.org/"`,
		`<link rel="icon" href="/static/icon.svg"`,
		"chapters 1 to " + strconv.Itoa(chapters),
	} {
		if !strings.Contains(first, want) {
			t.Errorf("the first page lacks %s", want)
		}
	}
	if strings.Contains(first, "noindex") {
		t.Error("the first page stays out of an index")
	}
	if !strings.Contains(missing, `<meta name="robots" content="noindex">`) {
		t.Error("the page for every other address can get into an index")
	}
	for _, own := range []string{"canonical", "og:url", "ld+json"} {
		if strings.Contains(missing, own) {
			t.Errorf("the page for every other address says %s, as if it were the first", own)
		}
	}
	if robots := string(all["robots.txt"]); !strings.Contains(robots, "Disallow: /data/\n") || !strings.Contains(robots, "Sitemap: https://example.org/sitemap.xml\n") {
		t.Errorf("robots.txt is %q", robots)
	}
	if !strings.Contains(string(all["sitemap.xml"]), "<loc>https://example.org/</loc>") {
		t.Errorf("sitemap.xml is %q", all["sitemap.xml"])
	}
	if !bytes.HasPrefix(all["card.png"], []byte("\x89PNG")) {
		t.Error("the picture for previews is no PNG")
	}

	// The names of the novel give away who is in it.
	c, err := s.Read(t.Context(), chapters)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range c.Listed {
		if strings.Contains(first, l.Name) {
			t.Errorf("the first page names %s", l.Name)
		}
	}

	icon, err := opened(t, all, "", 0).Get("/"+companion.Icon, false, "", Reader{})
	if err != nil {
		t.Fatal(err)
	}
	if len(all[companion.TitleFont]) == 0 {
		t.Error("the site lacks the font that its first page names")
	}
	if icon.Status != http.StatusOK || !bytes.Equal(icon.Body, all[companion.Icon]) || icon.Header.Get("Content-Type") != "image/svg+xml" {
		t.Errorf("the worker answers for the icon with status %d and type %q", icon.Status, icon.Header.Get("Content-Type"))
	}

	under, err := Files(t.Context(), s, program, Address{Host: "https://example.org", Base: "/codex"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := under["robots.txt"]; ok {
		t.Error("a site under a path has a robots.txt, which crawlers read at the root of a host only")
	}
	for _, want := range []string{`<link rel="canonical" href="https://example.org/codex/">`, `content="https://example.org/codex/card.png"`, `href="/codex/static/icon.svg"`} {
		if !strings.Contains(string(under["index.html"]), want) {
			t.Errorf("the first page under a path lacks %s", want)
		}
	}

	nowhere := files(t, s, "")
	for _, name := range []string{"sitemap.xml", "card.png"} {
		if _, ok := nowhere[name]; ok {
			t.Errorf("a site without an address has %s", name)
		}
	}
	for _, whole := range []string{"canonical", "og:url", "og:image", "ld+json"} {
		if strings.Contains(string(nowhere["index.html"]), whole) {
			t.Errorf("the first page of a site without an address says %s", whole)
		}
	}
	if robots := string(nowhere["robots.txt"]); !strings.Contains(robots, "Disallow: /data/\n") || strings.Contains(robots, "Sitemap") {
		t.Errorf("robots.txt without an address is %q", robots)
	}
}

func TestLocate(t *testing.T) {
	for _, c := range []struct {
		address, base string
		want          Address
	}{
		{"", "", Address{}},
		{"", "codex", Address{Base: "/codex"}},
		{"https://example.org", "", Address{Host: "https://example.org"}},
		{"https://example.org/", "", Address{Host: "https://example.org"}},
		{"https://name.example.org/codex/", "", Address{Host: "https://name.example.org", Base: "/codex"}},
		{"http://localhost:8080/codex", "/codex", Address{Host: "http://localhost:8080", Base: "/codex"}},
	} {
		if got, err := Locate(c.address, c.base); err != nil || got != c.want {
			t.Errorf("Locate(%q, %q) = %+v, %v; want %+v", c.address, c.base, got, err, c.want)
		}
	}
	for _, c := range [][2]string{{"example.org", ""}, {"ftp://example.org", ""}, {"https://example.org/?a=b", ""}, {"https://example.org/#a", ""}, {"https://me@example.org", ""}, {`https://example.org/a"b`, ""}, {"https://example.org/codex", "/other"}, {"https://example.org", "/codex"}} {
		if got, err := Locate(c[0], c[1]); err == nil {
			t.Errorf("Locate(%q, %q) = %+v, want an error", c[0], c[1], got)
		}
	}
	if root := (Address{Host: "https://example.org", Base: "/codex"}).Root(); root != "https://example.org/codex/" {
		t.Errorf("the first page is at %s", root)
	}
	if root := (Address{Base: "/codex"}).Root(); root != "" {
		t.Errorf("a site without a host has its first page at %s", root)
	}
}

func TestWrite(t *testing.T) {
	dir := t.TempDir()
	keep := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(keep, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	site := map[string][]byte{"worker.js": []byte("1"), "data/chapters-0001.json.gz": []byte("a"), "data/chapters-0101.json.gz": []byte("b")}
	if err := Write(dir, site); err == nil {
		t.Error("a directory with other files was written to")
	}
	if err := os.Remove(keep); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Write(dir, site); err != nil {
		t.Fatal(err)
	}
	delete(site, "data/chapters-0101.json.gz")
	if err := Write(dir, site); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "data", "chapters-0101.json.gz")); err == nil {
		t.Error("a part of the earlier site is left")
	}
}

func TestCleanBase(t *testing.T) {
	for in, want := range map[string]string{"": "", "/": "", "codex": "/codex", "/codex/": "/codex", "/a/b": "/a/b"} {
		if got, err := CleanBase(in); err != nil || got != want {
			t.Errorf("CleanBase(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{`/a"b`, "a b", "/a//b"} {
		if got, err := CleanBase(in); err == nil {
			t.Errorf("CleanBase(%q) = %q, want an error", in, got)
		}
	}
}

// The program is built only when a site is published, so its code is checked
// here.
func TestCompile(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a program")
	}
	p, err := Compile(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(p.Code, []byte("\x00asm")) || len(p.Starter) == 0 {
		t.Error("the program is no WebAssembly")
	}
}
