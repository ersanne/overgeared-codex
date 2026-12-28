package companion

import (
	"html"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"overgeared-codex/internal/demo"
	"overgeared-codex/internal/store"
)

// Every page of the demo novel that a link leads to opens. Of the pages that
// differ only in their numbers, a few stand for the others.
func TestEveryLinkOpensAPage(t *testing.T) {
	const upto, ofAShape = 30, 6
	chapters := demo.Novel(upto)
	// The demo gives levels to people only. Things have them too, and then a
	// chart of their own.
	guild := entity("Tallow Guild", "faction")
	for i := range 3 {
		chapters[i].Entities = append(chapters[i].Entities, guild)
		chapters[i].Events = append(chapters[i].Events, level("Tallow Guild", strconv.Itoa(i+2), "The Tallow Guild rises."))
	}
	s, err := store.Create(t.Context(), filepath.Join(t.TempDir(), "codex.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Build(t.Context(), store.Origin{}, chapters); err != nil {
		t.Fatal(err)
	}
	if err := s.Decide(t.Context(), demo.Decisions()...); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSortings(t.Context(), demo.Sortings()); err != nil {
		t.Fatal(err)
	}
	h := (&Server{Source: s}).Handler()
	open := func(path string) (int, string) {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.AddCookie(&http.Cookie{Name: "bookmark", Value: strconv.Itoa(upto)})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}

	link, numbers := regexp.MustCompile(`href="(/[^"#]*)`), regexp.MustCompile(`\d+`)
	found, shapes := map[string]bool{"/30": true}, map[string]int{}
	next := []string{"/30"}
	_, search := open("/30/entities?q=tallow")
	path := regexp.MustCompile(`href="(/30/entities/\d+)"`).FindStringSubmatch(after(t, search, "<h1"))
	if path == nil {
		t.Fatal("the search does not find the guild")
	}
	next = append(next, path[1], path[1]+"?show=values")
	charted := false
	for len(next) > 0 {
		path := next[0]
		next = next[1:]
		code, page := open(path)
		if code != http.StatusOK && code != http.StatusSeeOther {
			t.Errorf("%s: status %d: %s", path, code, strings.TrimSpace(page[:min(len(page), 200)]))
			continue
		}
		charted = charted || strings.Contains(page, `class="chart chart-wide"`)
		for _, m := range link.FindAllStringSubmatch(page, -1) {
			p := html.UnescapeString(m[1])
			shape := numbers.ReplaceAllString(p, "0")
			if found[p] || strings.HasPrefix(p, "/static/") || shapes[shape] == ofAShape {
				continue
			}
			found[p] = true
			shapes[shape]++
			next = append(next, p)
		}
	}
	if len(found) < 100 || !charted {
		t.Errorf("only %d pages, chart of a thing: %t", len(found), charted)
	}
}
