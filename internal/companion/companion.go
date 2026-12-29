// Package companion serves local web pages on which a reader looks up what
// the chapters say, up to the chapter they have reached.
package companion

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"overgeared-codex/internal/codex"
	"overgeared-codex/internal/fold"
	"overgeared-codex/internal/names"
)

var (
	//go:embed pages
	pages embed.FS
	//go:embed static
	static embed.FS
)

// Source is where the pages get what the chapters say.
type Source interface {
	// Chapters returns the numbers of the chapters that have results.
	Chapters(ctx context.Context) ([]int, error)
	// Read returns what the chapters up to upto say, and nothing from later
	// ones but the decisions about names.
	Read(ctx context.Context, upto int) (*codex.Codex, error)
}

// Server serves the pages. It asks the source for every request, so a page
// shows what was built or decided a moment ago, unless the source is Fixed.
type Server struct {
	Source Source
	// Quoteless is true if the source leaves out the quotes from the chapters.
	Quoteless bool
	// Editor stores corrections. The pages offer none if it is nil.
	Editor Editor
	// Fixed is true if the source never changes and requests come one at a
	// time. The server then keeps what it made of the chapters.
	Fixed bool
	kept  map[int]*known
}

// BookmarkCookie remembers the last chapter the reader has read.
const BookmarkCookie = "bookmark"

// maxChapter bounds the chapter numbers that are accepted, because pages hold
// lists as long as the chapter number.
const maxChapter = 100_000

// Handler returns the pages. Every page about the novel has the chapter it
// shows at the start of its path, which is at most the bookmark.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.start)
	mux.HandleFunc("GET /go", move)
	mux.HandleFunc("POST /bookmark", setBookmark)
	mux.HandleFunc("POST /follow", s.setFollowed)
	mux.HandleFunc("GET /{upto}", s.page("home.html", s.home))
	mux.HandleFunc("GET /{upto}/entities", s.page("entities.html", s.entities))
	mux.HandleFunc("GET /{upto}/entities/{id}", s.page("entity.html", s.entity))
	mux.HandleFunc("GET /{upto}/compare", s.page("compare.html", s.compare))
	mux.HandleFunc("GET /{upto}/characters", s.page("characters.html", s.characters))
	mux.HandleFunc("GET /{upto}/races", s.page("races.html", s.races))
	mux.HandleFunc("GET /{upto}/factions", s.page("factions.html", s.factions))
	mux.HandleFunc("GET /{upto}/places", s.page("places.html", s.places))
	mux.HandleFunc("GET /{upto}/armory", s.page("armory.html", s.armory))
	mux.HandleFunc("GET /{upto}/chronicle", s.page("chronicle.html", s.chronicle))
	mux.HandleFunc("GET /{upto}/chapters/{chapter}", s.page("chapter.html", s.chapter))
	mux.HandleFunc("GET /{upto}/follow", s.page("follow.html", s.whom))
	mux.HandleFunc("GET /{upto}/flagged", s.page("flagged.html", s.flagged))
	mux.HandleFunc("GET /{upto}/index.json", s.index)
	mux.HandleFunc("GET /{upto}/numbers", s.page("numbers.html", s.numbers))
	mux.HandleFunc("GET /{upto}/numbers.json", s.mesh)
	if s.Editor != nil {
		s.editRoutes(mux)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; script-src 'self'; font-src 'self'; connect-src 'self'; img-src 'self' data:; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "no-store")
		// The mux cannot tell /static/ from a chapter, so it does not see it.
		if strings.HasPrefix(r.URL.Path, "/static/") && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			serveStatic(w, r)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// serveStatic serves the embedded files. Their addresses change with their
// content (see asset), so a browser may keep them, unlike the pages.
func serveStatic(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/")
	if info, err := fs.Stat(static, name); err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	if strings.HasSuffix(name, ".woff2") {
		w.Header().Set("Content-Type", "font/woff2")
	}
	http.ServeFileFS(w, r, static, name)
}

// Icon is the path of the icon of the pages.
const Icon = "static/icon.svg"

// TitleFont is the path of the font of the titles.
const TitleFont = "static/fonts/grenze-latin.woff2"

// Static returns the embedded file that is served under a path, such as Icon.
func Static(name string) ([]byte, error) { return static.ReadFile(name) }

// version is a short hash of the embedded static files.
var version = func() string {
	h := sha256.New()
	err := fs.WalkDir(static, "static", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		content, err := static.ReadFile(name)
		fmt.Fprintf(h, "%s %d\n", name, len(content))
		h.Write(content)
		return err
	})
	if err != nil {
		panic(err)
	}
	return hex.EncodeToString(h.Sum(nil))[:10]
}()

// asset returns the address of a static file, such as "base.css".
func asset(name string) string { return "/static/" + name + "?v=" + version }

// segment is a part of a sentence, which leads to an entity if it has an ID.
type segment struct {
	Text string
	ID   int64
}

// linked cuts a sentence so that the first mention of each name can lead to
// its entity.
func linked(sentence string, refs ...refView) []segment {
	type found struct {
		at, end int
		id      int64
	}
	var all []found
	for _, r := range refs {
		if r.ID == 0 || r.Text == "" {
			continue
		}
		at := strings.Index(sentence, r.Text)
		end := at + len(r.Text)
		if at >= 0 && !slices.ContainsFunc(all, func(f found) bool { return at < f.end && f.at < end }) {
			all = append(all, found{at, end, r.ID})
		}
	}
	slices.SortFunc(all, func(x, y found) int { return cmp.Compare(x.at, y.at) })
	var segments []segment
	done := 0
	for _, f := range all {
		if f.at > done {
			segments = append(segments, segment{Text: sentence[done:f.at]})
		}
		segments = append(segments, segment{sentence[f.at:f.end], f.id})
		done = f.end
	}
	if done < len(sentence) {
		segments = append(segments, segment{Text: sentence[done:]})
	}
	return segments
}

// bookmark returns the last chapter the reader has read, and false if the
// request does not say.
func bookmark(r *http.Request) (int, bool) {
	c, err := r.Cookie(BookmarkCookie)
	if err != nil {
		return 0, false
	}
	n, err := chapterNumber(c.Value)
	return n, err == nil
}

// start sends the reader to the chapter they have read up to, and otherwise
// asks for it. It does not guess, because any guess can be too far.
func (s *Server) start(w http.ResponseWriter, r *http.Request) {
	if n, ok := bookmark(r); ok {
		http.Redirect(w, r, pageAt(n, ""), http.StatusSeeOther)
		return
	}
	s.page("start.html", func(*view, *http.Request) error { return nil })(w, r)
}

// own reports whether a request comes from these pages, as far as the browser
// tells, and not from another site.
func own(r *http.Request) bool {
	site := r.Header.Get("Sec-Fetch-Site")
	return site == "" || site == "same-origin" || site == "none"
}

// setBookmark remembers the chapter the reader has read up to. It is the only
// way the bookmark changes, and another site cannot use it.
func setBookmark(w http.ResponseWriter, r *http.Request) {
	if !own(r) {
		http.Error(w, "the bookmark is only set from these pages", http.StatusForbidden)
		return
	}
	n, err := chapterNumber(r.PostFormValue("chapter"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: BookmarkCookie, Value: strconv.Itoa(n), Path: "/", MaxAge: 365 * 24 * 60 * 60, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	http.Redirect(w, r, pageAt(n, r.PostFormValue("page")), http.StatusSeeOther)
}

// move shows the page the reader is on as of another chapter. The bookmark
// stays.
func move(w http.ResponseWriter, r *http.Request) {
	n, err := chapterNumber(r.FormValue("view"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, pageAt(n, r.FormValue("page")), http.StatusSeeOther)
}

// pageAt returns the address of a page as of chapter n. The page is its path
// after the chapter, with a query if it has one. Anything else leads to the
// landing page of the chapter.
func pageAt(n int, page string) string {
	path, query, _ := strings.Cut(page, "?")
	if !strings.HasPrefix(path, "/") || path == "/" {
		path = ""
	}
	// The path starts with the number, so it cannot lead to another site.
	u := url.URL{Path: fmt.Sprintf("/%d%s", n, path)}
	if values, err := url.ParseQuery(query); err == nil {
		u.RawQuery = values.Encode()
	}
	return u.String()
}

func chapterNumber(s string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 1 || n > maxChapter {
		return 0, errors.New("give the chapter as a number from 1 on")
	}
	return n, nil
}

var (
	// errUnknown is returned for everything the reader cannot see. It does not
	// say whether a later chapter has it.
	errUnknown = errors.New("the chapters up to here hold nothing at this address")
	// errNoBookmark is returned while the reader has not said what they read.
	errNoBookmark = errors.New("no chapter chosen")
	// errPast is returned for a chapter after the bookmark.
	errPast = errors.New("past the bookmark")
)

// redirect is returned by what answers with another page.
type redirect string

func (r redirect) Error() string { return "see " + string(r) }

func formatID(id int64) string { return strconv.FormatInt(id, 10) }

// page answers with a template filled by fill.
func (s *Server) page(name string, fill func(*view, *http.Request) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		v, err := s.view(r)
		if err == nil && v.Upto > 0 {
			// Only the page of an entity has an ID in its path.
			subject, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
			err = s.timeline(r.Context(), v, subject)
		}
		if err == nil {
			err = fill(v, r)
		}
		var to redirect
		if errors.As(err, &to) {
			http.Redirect(w, r, string(to), http.StatusSeeOther)
			return
		}
		render(w, name, v, err)
	}
}

// render writes the template of the page, or the one that err calls for.
func render(w http.ResponseWriter, name string, v *view, err error) {
	status := http.StatusOK
	switch {
	case errors.Is(err, errUnknown):
		name, status, err = "unknown.html", http.StatusNotFound, nil
	case errors.Is(err, errNoBookmark):
		name, err = "start.html", nil
	case errors.Is(err, errPast):
		name, status, err = "past.html", http.StatusForbidden, nil
	}
	var body bytes.Buffer
	if err == nil {
		err = templates[name].Execute(&body, v)
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	body.WriteTo(w)
}

// view is what the templates show. Apart from the Timeline, which reaches the
// bookmark, it holds nothing from chapters after Upto, except how far the
// results reach.
type view struct {
	// Upto is the chapter the page shows, or 0 if it shows none.
	Upto int
	// Bookmark is the last chapter that was read, or 0 if none was chosen.
	Bookmark int
	// Past is the chapter after the bookmark that was asked for.
	Past int
	// Page is the path of the page after the chapter, with its query.
	Page string
	// Section names the part of the site that the page belongs to.
	Section string
	// Query is the text that is looked up.
	Query string
	// Last is the last chapter with results, and Missing are the chapters
	// up to Upto without any.
	Last    int
	Missing []int

	Timeline *timelineView
	Home     *homeView
	Compare  *compareView
	Kinds    []kindView
	Kind     string
	// Sort is the sort of the kind that the list keeps to, and Sorts what it
	// offers. Both are empty unless a kind is picked.
	Sort  string
	Sorts []choice
	Shown int
	// Asked is true if the address picks a kind or looks something up. Without
	// that the list names no entity.
	Asked   bool
	Entity  *entityView
	Chapter *chapterView
	Events  []eventView
	Listed  []listedView
	Flagged *flaggedView

	Characters *charactersView
	Races      *racesView
	Factions   *factionsView
	Places     *placesView
	Armory     *armoryView
	Chronicle  *chronicleView
	Whom       *whomView
	Numbers    *numbersView

	// Follow are whom the reader chose to follow on the timeline.
	Follow []int64
	// Quoteless is true if no event comes with its quote.
	Quoteless bool
	// Editable is true if the pages offer to correct what they show, and Edit
	// is what a form for that shows.
	Editable bool
	Edit     *editView
	// Endings is true if the events say which ties have ended. Results of
	// older prompts do not.
	Endings bool

	// numbers are the chapters with results.
	numbers []int
	*known
}

// known is what the chapters up to one of them say, and what follows from it.
type known struct {
	book      *names.Book
	decisions []names.Decision
	sortings  []names.Sorting
	narrators map[int]names.Name
	entities  []names.Entity
	// owner is the place in entities of each listed name.
	owner  map[int64]int
	listed []codex.Listed
	events []codex.Event
	// about holds the events of each entity, and states what they come to,
	// once something asks for them.
	about  [][]codex.Event
	states map[int]fold.State
	// decided holds the events that stand for the factions that were decided for
	// each entity, and ranks what somebody is in one, by the two entities.
	decided map[int][]codex.Event
	ranks   map[[2]int]string
	// whole is what each place and faction belongs to, and parts are those that
	// belong to each, the most mentioned first. lies is what each lies in.
	whole map[int]int
	lies  map[int]int
	// laid is lies with those whose outer one came to its end, which still lie
	// where it was.
	laid map[int]int
	// lost are the parts that each one that came to its end had until then.
	lost  map[int][]int
	parts map[int][]int
	// measures holds the attributes with a value of each entity, once something
	// asks for them.
	measures []map[string]bool
}

// view loads what the request may show. It loads nothing for a reader without
// a bookmark, or for a chapter after it.
func (s *Server) view(r *http.Request) (*view, error) {
	ctx := r.Context()
	v := &view{Quoteless: s.Quoteless, Editable: s.Editor != nil, known: &known{}}
	upto := 0
	if value := r.PathValue("upto"); value != "" {
		n, err := chapterNumber(value)
		if err != nil {
			return v, errUnknown
		}
		upto = n
		_, page, _ := strings.Cut(r.URL.Path[1:], "/")
		if page != "" {
			v.Page = "/" + page
		}
		if r.URL.RawQuery != "" && page != "" {
			v.Page += "?" + r.URL.RawQuery
		}
		v.Section, _, _ = strings.Cut(page, "/")
		bookmarked, ok := bookmark(r)
		if !ok {
			return v, errNoBookmark
		}
		v.Bookmark = bookmarked
		if upto > bookmarked {
			v.Past = upto
			return v, errPast
		}
	}
	numbers, err := s.Source.Chapters(ctx)
	if err != nil {
		return nil, err
	}
	v.numbers = numbers
	if len(numbers) > 0 {
		v.Last = numbers[len(numbers)-1]
	}
	if upto == 0 {
		return v, nil
	}
	v.Upto, v.Follow = upto, followed(r)
	v.Missing = missing(numbers, min(v.Upto, v.Last))
	v.known, err = s.known(ctx, upto)
	if err != nil {
		return nil, err
	}
	v.Endings = slices.ContainsFunc(v.events, func(e codex.Event) bool { return e.Change != "" })
	return v, nil
}

// missing returns the chapters up to upto that are not among numbers, which
// are sorted.
func missing(numbers []int, upto int) []int {
	var all []int
	for n := 1; n <= upto; n++ {
		if _, ok := slices.BinarySearch(numbers, n); !ok {
			all = append(all, n)
		}
	}
	return all
}

// known reads the chapters up to upto. Nothing later reaches a view.
func (s *Server) known(ctx context.Context, upto int) (*known, error) {
	if k := s.kept[upto]; k != nil {
		return k, nil
	}
	c, err := s.Source.Read(ctx, upto)
	if err != nil {
		return nil, err
	}
	k := &known{listed: c.Listed, events: c.Events, book: c.Book(), decisions: c.Decisions, sortings: c.Sortings, narrators: c.Narrators, owner: map[int64]int{}}
	k.entities, _ = k.book.Entities(upto)
	for i, e := range k.entities {
		for _, id := range e.Mentions {
			k.owner[id] = i
		}
	}
	k.belong()
	if s.Fixed {
		// A page needs two at most: its chapter and the bookmark.
		if len(s.kept) >= 3 {
			clear(s.kept)
		}
		if s.kept == nil {
			s.kept = map[int]*known{}
		}
		s.kept[upto] = k
	}
	return k, nil
}

// kinds is the order in which the kinds of entities are listed.
var kinds = []string{"character", "monster", "faction", "place", "quest", "class", "title", "skill", "item", "other"}

type kindView struct {
	Kind     string
	Entities []rowView
	// Matches counts the entities with the name that is looked up.
	Matches int
	// Listed counts those of them that are of the sort the list keeps to.
	Listed int
	// Rows are those that the address asks for, and All leads to the rest of
	// them, or is empty if there is no more.
	Rows []rowView
	All  string
	// Names are those that the most chapters mention.
	Names []string
}

type rowView struct {
	ID      int64
	Entity  names.Entity
	Aliases []names.Spelling
	Events  int
	Flagged int
	// Now is what the list of entities shows beside the name.
	Now rosterNow
	// Outer is what a place lies in or a faction belongs to, and Depth how deep
	// it stands below others in the list.
	Outer refView
	Depth int
	// Hidden is true if the address asks for something else.
	Hidden bool
}

func (v *view) row(i int) rowView {
	e := v.entities[i]
	row := rowView{ID: e.Mentions[0], Entity: e}
	for _, spelling := range e.Spellings {
		if names.Of(spelling.Text, e.Kind) != names.Of(e.Name, e.Kind) {
			row.Aliases = append(row.Aliases, spelling)
		}
	}
	return row
}

// rows returns a row for every entity, in the order of the entities.
func (v *view) rows() []rowView {
	rows := make([]rowView, len(v.entities))
	for i := range v.entities {
		rows[i] = v.row(i)
		for _, e := range v.eventsOf(i) {
			rows[i].Events++
			if len(e.Problems) > 0 {
				rows[i].Flagged++
			}
		}
	}
	return rows
}

// eventsOf returns the events that name the entity as subject or object.
func (k *known) eventsOf(i int) []codex.Event {
	if k.about == nil {
		k.about = make([][]codex.Event, len(k.entities))
		for _, e := range k.events {
			subject, isSubject := k.owner[e.SubjectID]
			object, isObject := k.owner[e.ObjectID]
			if isSubject {
				k.about[subject] = append(k.about[subject], e)
			}
			if isObject && !(isSubject && subject == object) {
				k.about[object] = append(k.about[object], e)
			}
		}
	}
	return k.about[i]
}

// state returns what is known about the entity.
func (k *known) state(i int) fold.State {
	s, ok := k.states[i]
	if !ok {
		s = k.past(i, fold.Of(i, k.statedOf(i), k.owner))
		if k.states == nil {
			k.states = map[int]fold.State{}
		}
		k.states[i] = s
	}
	return s
}

// byKind groups the rows by kind, in the order of kinds.
func byKind(rows []rowView) []kindView {
	var all []kindView
	for _, kind := range kinds {
		k := kindView{Kind: kind}
		for _, row := range rows {
			if row.Entity.Kind == kind {
				k.Entities = append(k.Entities, row)
			}
		}
		if len(k.Entities) > 0 {
			all = append(all, k)
		}
	}
	return all
}

type entityView struct {
	rowView
	State fold.State
	// Show is the part of the page that is shown, empty for the overview, and
	// Parts are all of them.
	Show  string
	Parts []choice
	// Facts, News and Telling are the overview: what is asked first, what
	// changed last, and the values that an item, a skill or a place is judged
	// by.
	Facts   []factView
	News    []eventView
	Telling []fold.Stat
	// Comparable is true if something else has values of the same sort.
	Comparable bool
	// Folds are the lists of what is linked to it.
	Folds []foldView
	// Level is nil if no level is stated.
	Level *levelNow
	// Holders is nil unless the entity is a thing that someone has.
	Holders *holders
	Sheet   valueSheet
	// Presence shows in which chapters it appears, Web whom it is tied to,
	// and Record how its fights ended. The last two are nil if there is too
	// little to show.
	Presence presenceView
	Web      *webView
	Record   *recordView
	// Life is what a character or a monster went through, or nil if there is
	// too little for it. It holds the levels and the fights too.
	Life *lifeView
	// Rivals are whom a character or a monster is measured against, and Hands
	// the way of an item from holder to holder. Each is nil if there is too
	// little for it.
	Rivals *rivalsView
	Hands  *handsView
	// Follow is the button that puts it on the timeline, or nil.
	Follow *followView
	// Path is what a place or a faction is inside of, or nil.
	Path *pathView
	// Fate is what became of a being, a place, a faction or an item.
	Fate fateView
	// Intro says who somebody is in what the chapters state, or is nil. About is
	// the description that says most of what the others say too.
	Intro *introView
	About descriptionView
	// People is how many a faction has, or 0.
	People int
	// Levels are the exact levels the chapters state.
	Levels []pointView
	// Wide and Narrow draw Levels, and are nil for fewer than two or if Life
	// draws them.
	Wide, Narrow *levelChart
	// Descriptions are what the chapters say about who or what it is, the
	// latest first.
	Descriptions []descriptionView
	// Types counts the events by type, and Type is the one that is shown,
	// or empty for all.
	Types []typeCount
	Type  string
	// Chapters are those of one page of events, the latest first, and Earlier
	// and Later the addresses of the other pages, or empty.
	Chapters       []chapterEvents
	Earlier, Later string
	// Borrowed is false if no event names a passing state, so that borrowed
	// powers cannot be told from lasting ones.
	Borrowed bool
}

type descriptionView struct {
	Chapter int
	Text    string
}

type typeCount struct {
	Type  string
	Count int
}

type chapterEvents struct {
	Number int
	Events []eventView
	// Lead is the first of them in words, and Open is true if they show unasked.
	Lead string
	Open bool
}

func (s *Server) entity(v *view, r *http.Request) error {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return errUnknown
	}
	i, ok := v.owner[id]
	if !ok {
		return errUnknown
	}
	entries := v.entries()
	e := v.sheet(i, entries)
	e.Type = r.FormValue("type")
	v.Entity = e
	v.Section = sectionOf(e.Entity.Kind)

	for _, l := range slices.Backward(v.listed) {
		if o, ok := v.owner[l.ID]; ok && o == i && l.Description != "" {
			e.Descriptions = append(e.Descriptions, descriptionView{l.Chapter, l.Description})
		}
	}

	counts := map[string]int{}
	e.Borrowed = slices.ContainsFunc(v.events, func(event codex.Event) bool { return event.Temporary != "" })
	var all []chapterEvents
	for _, event := range v.eventsOf(i) {
		counts[event.Type]++
		if e.Type != "" && e.Type != event.Type {
			continue
		}
		if len(all) == 0 || all[len(all)-1].Number != event.Chapter {
			all = append(all, chapterEvents{Number: event.Chapter})
		}
		last := &all[len(all)-1]
		last.Events = append(last.Events, v.event(event))
	}
	show := r.FormValue("show")
	if show == "" && (e.Type != "" || r.FormValue("before") != "") {
		show = "events"
	}
	if names.Links(e.Entity.Kind) {
		e.Path = v.path(i)
	}
	e.Folds = v.folds(e)
	e.Parts, e.Show = v.partsOf(e, show)
	if e.Show == "" {
		v.overview(i, e, entries)
	}
	// Without a chapter to go back from, the latest page is shown.
	before, _ := chapterNumber(r.FormValue("before"))
	e.Chapters, e.Earlier, e.Later = pageOfChapters(all, before, func(before int) string {
		q := url.Values{"show": {"events"}}
		if e.Type != "" {
			q.Set("type", e.Type)
		}
		if before > 0 {
			q.Set("before", strconv.Itoa(before))
		}
		return "?" + q.Encode()
	})
	shown := 0
	for _, c := range e.Chapters {
		shown += len(c.Events)
	}
	for n := range e.Chapters {
		c := &e.Chapters[n]
		c.Open = n == 0 || shown <= openEvents
		for _, part := range v.Said(c.Events[0].Event) {
			c.Lead += part.Text
		}
	}
	for t, n := range counts {
		e.Types = append(e.Types, typeCount{t, n})
	}
	slices.SortFunc(e.Types, func(x, y typeCount) int {
		return cmp.Or(cmp.Compare(y.Count, x.Count), cmp.Compare(x.Type, y.Type))
	})
	return nil
}

type eventView struct {
	codex.Event
	SubjectRef refView
	ObjectRef  refView
	OwnerRef   refView
	SpeakerRef refView
}

// Tie says what happens to the tie between subject and object, or is empty if
// nothing does.
func (e eventView) Tie() string {
	if e.Change == "none" || e.Change == "has" {
		return ""
	}
	return e.Change
}

// refView is a name as a chapter writes it, with the entity it belongs to.
type refView struct {
	Text string
	// ID leads to the page of the entity. It is 0 if there is none, as for
	// something the chapter leaves unnamed.
	ID int64
	// Known is the name of the entity if it differs from Text.
	Known string
}

func (v *view) ref(mention int64, text string) refView {
	i, ok := v.owner[mention]
	if !ok {
		return refView{Text: text}
	}
	e := v.entities[i]
	r := refView{Text: text, ID: e.Mentions[0]}
	if names.Of(text, e.Kind) != names.Of(e.Name, e.Kind) {
		r.Known = e.Name
	}
	return r
}

func (v *view) event(e codex.Event) eventView {
	return eventView{e, v.ref(e.SubjectID, e.Subject), v.ref(e.ObjectID, e.Object), v.ref(e.OwnerID, e.Owner), v.ref(e.SpeakerID, e.Speaker)}
}

// Link returns the entity behind a link of a state.
func (v *view) Link(r fold.Ref) refView {
	if r.Entity < 0 {
		return refView{Text: r.Name}
	}
	e := v.entities[r.Entity]
	return refView{Text: e.Name, ID: e.Mentions[0]}
}

// HeldBy is the heading of those who have a link of the kind to an entity.
func (v *view) HeldBy(kind string) string {
	switch kind {
	case "affiliation":
		return "Who is tied to it"
	case "item":
		if !v.Endings {
			return "Who has or had this item"
		}
	}
	return "Who has this " + kind
}

type chapterView struct {
	Number   int
	Previous int
	Next     int
	// Results is false for a chapter that has not been read for results.
	Results bool
	// Untold is true if the chapter has a narrator that it does not name.
	Untold bool
	// Changed is what the chapter changed, and Fights the ones it tells.
	Changed []changeView
	Fights  []entryView
}

type listedView struct {
	codex.Listed
	Ref refView
}

func (s *Server) chapter(v *view, r *http.Request) error {
	number, err := chapterNumber(r.PathValue("chapter"))
	if err != nil {
		return errUnknown
	}
	// A view moved to before the chapter shows the chapter it moved to.
	if number > v.Upto {
		return redirect(pageAt(v.Upto, "/chapters/"+strconv.Itoa(v.Upto)))
	}
	// The field that goes to another chapter sends it as a query.
	if to := r.FormValue("to"); to != "" {
		n, err := chapterNumber(to)
		if err != nil {
			return errUnknown
		}
		return redirect(pageAt(v.Upto, "/chapters/"+strconv.Itoa(n)))
	}
	v.Chapter = &chapterView{Number: number, Previous: number - 1}
	_, v.Chapter.Results = slices.BinarySearch(v.numbers, number)
	v.Chapter.Untold = v.untold(number)
	v.Chapter.Changed = v.changed(number, number, chapterChanges)
	for _, e := range v.entries() {
		if e.Chapter == number && e.Fight != nil && !e.Past {
			v.Chapter.Fights = append(v.Chapter.Fights, e)
		}
	}
	if number < v.Upto {
		v.Chapter.Next = number + 1
	}
	v.list(func(chapter int, _ []string) bool { return chapter == number })
	return nil
}

// flaggedChapters is how many chapters the page of flagged items shows at once.
const flaggedChapters = 30

type flaggedView struct {
	// Events, Names and Chapters count everything flagged up to the view.
	Events, Names, Chapters int
	// Groups are the chapters shown, the newest first.
	Groups []flaggedGroup
	// Before limits the page to earlier chapters, and Earlier is that limit
	// for the next page. Each is 0 if there is none.
	Before, Earlier int
}

type flaggedGroup struct {
	Chapter int
	Events  []eventView
	Listed  []listedView
}

func (s *Server) flagged(v *view, r *http.Request) error {
	v.list(func(_ int, problems []string) bool { return len(problems) > 0 })
	groups := map[int]*flaggedGroup{}
	group := func(chapter int) *flaggedGroup {
		g, ok := groups[chapter]
		if !ok {
			g = &flaggedGroup{Chapter: chapter}
			groups[chapter] = g
		}
		return g
	}
	for _, e := range v.Events {
		g := group(e.Chapter)
		g.Events = append(g.Events, e)
	}
	for _, l := range v.Listed {
		g := group(l.Chapter)
		g.Listed = append(g.Listed, l)
	}
	f := &flaggedView{Events: len(v.Events), Names: len(v.Listed), Chapters: len(groups)}
	// Anything that is not a chapter number shows the newest ones.
	f.Before, _ = chapterNumber(r.FormValue("before"))
	chapters := slices.Sorted(maps.Keys(groups))
	slices.Reverse(chapters)
	for _, n := range chapters {
		if f.Before > 0 && n >= f.Before {
			continue
		}
		if len(f.Groups) == flaggedChapters {
			f.Earlier = f.Groups[len(f.Groups)-1].Chapter
			break
		}
		f.Groups = append(f.Groups, *groups[n])
	}
	v.Flagged = f
	return nil
}

// list shows the entities and events that keep accepts, as they were
// recorded.
func (v *view) list(keep func(chapter int, problems []string) bool) {
	for _, l := range v.listed {
		if keep(l.Chapter, l.Problems) {
			v.Listed = append(v.Listed, listedView{l, v.ref(l.ID, l.Name)})
		}
	}
	for _, e := range v.events {
		if keep(e.Chapter, e.Problems) {
			v.Events = append(v.Events, v.event(e))
		}
	}
}

// many returns the word for several things of a kind.
func many(kind string) string {
	switch kind {
	case "class":
		return "classes"
	case "other":
		return "other"
	}
	return kind + "s"
}

type listedKind struct {
	Kind   string
	Listed []listedView
}

// listedByKind groups what a chapter lists by kind, in the order of kinds.
func listedByKind(listed []listedView) []listedKind {
	var all []listedKind
	for _, kind := range kinds {
		k := listedKind{Kind: kind}
		for _, l := range listed {
			if l.Kind == kind {
				k.Listed = append(k.Listed, l)
			}
		}
		if len(k.Listed) > 0 {
			all = append(all, k)
		}
	}
	return all
}

var templates = parse()

func parse() map[string]*template.Template {
	funcs := template.FuncMap{
		"asset":     asset,
		"thousands": fold.Thousands,
		"linked":    linked,
		"plural": func(n int, one, many string) string {
			if n == 1 {
				return "1 " + one
			}
			return fmt.Sprintf("%d %s", n, many)
		},
		// tail returns the last n statements.
		"tail": func(n int, all []fold.Statement) []fold.Statement { return all[max(0, len(all)-n):] },
		// head returns the first n values of an entity, and rest the others.
		"head":   func(n int, all []fold.Stat) []fold.Stat { return all[:min(n, len(all))] },
		"rest":   func(n int, all []fold.Stat) []fold.Stat { return all[min(n, len(all)):] },
		"add":    func(a, b int) int { return a + b },
		"emblem": emblem,
		// marked reports whether a kind has a drawing of its own for each entity.
		"marked":  func(kind string) bool { return kind == "faction" || kind == "item" },
		"firstOf": firstOf,
		"restOf":  restOf,
		// on passes an item to a template together with the page it is on.
		"on": func(v *view, item any) map[string]any { return map[string]any{"V": v, "Item": item} },
		// The comparison puts what a part of it shows into one value, and draws
		// the bar of the left side up to the middle.
		"courseOf":  courseOf,
		"holdingOf": holdingOf,
		"hasSideOf": hasSideOf,
		"barStart":  func(length float64) float64 { return 50 - length },
		// many names several things of a kind.
		"many":       many,
		"linkNames":  linkNames,
		"attributes": attributes,
		// The list of a kind is cut after the first ones.
		"listedFirst": func() int { return listedFirst },
		"shownLines":  func() int { return shownLines },
		// pick is what a list of choices is made of.
		"pick":   func(is string, from []string) map[string]any { return map[string]any{"Is": is, "From": from} },
		"byKind": listedByKind,
		"being":  being,
		"called": called,
	}
	layout := template.Must(template.New("layout.html").Funcs(funcs).ParseFS(pages, "pages/layout.html", "pages/emblems.html"))
	all := map[string]*template.Template{}
	for _, name := range []string{"start.html", "past.html", "home.html", "compare.html", "entities.html", "entity.html", "chapter.html", "flagged.html", "unknown.html",
		"characters.html", "races.html", "factions.html", "places.html", "armory.html", "chronicle.html", "follow.html", "numbers.html",
		"edit-event.html", "edit-entity.html", "edit-names.html", "edit-narrator.html", "edit-links.html", "corrections.html"} {
		all[name] = template.Must(template.Must(layout.Clone()).ParseFS(pages, "pages/"+name))
	}
	return all
}
