// Package review serves a local web page on which a person judges the
// claims of extraction runs, which builds the answer key that runs are
// scored against.
package review

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"overgeared-codex/internal/corpus"
	"overgeared-codex/internal/eval"
	"overgeared-codex/internal/textmatch"
)

//go:embed page.html
var page []byte

// Server serves the review page for a set of chapters.
type Server struct {
	// Chapters is the directory of the imported chapters, and Gold the one
	// of the answer key.
	Chapters string
	Gold     string
	// Runs are the extraction runs whose claims are judged.
	Runs []eval.Source
	// Numbers lists the chapters to review.
	Numbers []int

	mu sync.Mutex // one request at a time reads and writes the answer key
}

// Handler returns the page and its API.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'")
		w.Write(page)
	})
	mux.HandleFunc("GET /api/chapters", s.handle(s.list))
	mux.HandleFunc("GET /api/chapters/{number}", s.handle(s.show))
	mux.HandleFunc("POST /api/chapters/{number}/verdict", s.handle(s.judge))
	mux.HandleFunc("POST /api/chapters/{number}/attribute", s.handle(s.attribute))
	mux.HandleFunc("POST /api/chapters/{number}/items", s.handle(s.add))
	return mux
}

// A badRequest is an error that the request caused.
type badRequest string

func (e badRequest) Error() string { return string(e) }

func (s *Server) handle(do func(r *http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			// A page of another site cannot send JSON here without the
			// browser asking this server first, which it does not answer.
			if kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); kind != "application/json" {
				http.Error(w, "send JSON", http.StatusUnsupportedMediaType)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		}
		s.mu.Lock()
		result, err := do(r)
		s.mu.Unlock()

		var bad badRequest
		switch {
		case errors.As(err, &bad):
			http.Error(w, err.Error(), http.StatusBadRequest)
		case err != nil:
			http.Error(w, err.Error(), http.StatusInternalServerError)
		default:
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(result)
		}
	}
}

// A chapter with what the runs and the answer key say about it.
type chapter struct {
	number int
	text   textmatch.Text
	gold   *eval.Gold
	runs   []eval.Run
	absent []string // runs without a result for the chapter
}

func (s *Server) load(r *http.Request) (*chapter, error) {
	number, err := strconv.Atoi(r.PathValue("number"))
	if err != nil || !slices.Contains(s.Numbers, number) {
		return nil, badRequest("no such chapter under review")
	}
	return s.loadNumber(number)
}

func (s *Server) loadNumber(number int) (*chapter, error) {
	ch, err := corpus.Load(s.Chapters, number)
	if err != nil {
		return nil, err
	}
	c := &chapter{number: number, text: textmatch.NewText(ch.Text)}
	if c.gold, err = eval.Load(s.Gold, number, c.text); err != nil {
		return nil, err
	}
	names := false
	for _, source := range s.Runs {
		run, _, err := source.Run(number, c.text)
		if errors.Is(err, fs.ErrNotExist) {
			c.absent = append(c.absent, source.Name)
			continue
		}
		if err != nil {
			return nil, err
		}
		c.runs = append(c.runs, run)
		names = c.gold.JudgeNames(run.Claims, c.text) || names
	}
	if names {
		return c, c.gold.Save(s.Gold)
	}
	return c, nil
}

// The view of a chapter that the page shows. Positions count UTF-16 code
// units of the text, as the strings of a browser do.
type chapterView struct {
	Number int        `json:"number"`
	Text   string     `json:"text"`
	Runs   []string   `json:"runs"`
	Absent []string   `json:"absent"`
	Items  []itemView `json:"items"`
}

type itemView struct {
	// Item goes back to the server unchanged with a verdict.
	Item       eval.Item       `json:"item"`
	Attributes []attributeView `json:"attributes"`
	Values     []string        `json:"values"`
	Runs       []string        `json:"runs"`
	Verdict    string          `json:"verdict"`
	Source     string          `json:"source"`
	// Model and Note are what a model said about the item. Todo says
	// whether a person still has to look at it, and Sample whether it is
	// one of the model's right verdicts drawn for a check.
	Model    string   `json:"model"`
	Note     string   `json:"note"`
	Todo     bool     `json:"todo"`
	Sample   bool     `json:"sample"`
	Value    *[2]int  `json:"value"`
	Evidence [][2]int `json:"evidence"`
}

type attributeView struct {
	Text  string `json:"text"`
	Wrong bool   `json:"wrong"`
}

func (c *chapter) view() chapterView {
	units := newUnits(c.text.Original)
	place := func(span textmatch.Span) [2]int {
		start, end := c.text.OriginalSpan(span)
		return [2]int{units.fromByte(start), units.fromByte(end)}
	}

	view := chapterView{Number: c.number, Text: c.text.Original, Runs: []string{}, Absent: c.absent, Items: []itemView{}}
	for _, run := range c.runs {
		view.Runs = append(view.Runs, run.Name)
	}
	for _, cand := range c.gold.Pool(c.runs, c.text) {
		item := itemView{
			Item: cand.Item, Values: cand.Values, Runs: cand.Runs,
			Verdict: cand.Verdict, Source: cand.Source, Evidence: [][2]int{},
			Model: cand.Model, Note: cand.Note, Todo: cand.Pending(), Sample: sample(cand),
		}
		for _, attribute := range cand.Attributes {
			wrong := slices.Contains(cand.WrongAttributes, textmatch.Normalize(attribute))
			item.Attributes = append(item.Attributes, attributeView{attribute, wrong})
		}
		if span, ok := cand.Span(); ok {
			at := place(span)
			item.Value = &at
		}
		for _, span := range cand.Evidence {
			item.Evidence = append(item.Evidence, place(span))
		}
		view.Items = append(view.Items, item)
	}
	return view
}

func (s *Server) show(r *http.Request) (any, error) {
	c, err := s.load(r)
	if err != nil {
		return nil, err
	}
	return c.view(), nil
}

// sample reports whether a candidate is a right verdict of a model that
// was drawn for a check and that no person has checked yet.
func sample(c eval.Candidate) bool {
	return c.Check && c.Source == eval.ByModel
}

// list returns, for each chapter, how many candidates a person still has
// to look at, and how many of those are the sample.
func (s *Server) list(*http.Request) (any, error) {
	type entry struct {
		Number int `json:"number"`
		Items  int `json:"items"`
		Todo   int `json:"todo"`
		Sample int `json:"sample"`
	}
	entries := []entry{}
	for _, number := range s.Numbers {
		c, err := s.loadNumber(number)
		if err != nil {
			return nil, err
		}
		e := entry{Number: number}
		for _, cand := range c.gold.Pool(c.runs, c.text) {
			e.Items++
			if cand.Pending() {
				e.Todo++
			}
			if sample(cand) {
				e.Sample++
			}
		}
		entries = append(entries, e)
	}
	return entries, nil
}

func (s *Server) judge(r *http.Request) (any, error) {
	var req struct {
		Item    eval.Item `json:"item"`
		Verdict string    `json:"verdict"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return nil, badRequest("the request is not valid JSON")
	}
	if !slices.Contains(eval.Kinds, req.Item.Kind) || !slices.Contains([]string{eval.Right, eval.Wrong, ""}, req.Verdict) {
		return nil, badRequest("unknown kind of item or verdict")
	}
	c, err := s.load(r)
	if err != nil {
		return nil, err
	}
	source := eval.ByPerson
	if old, ok := c.gold.Judgment(req.Item); ok && (old.Source == eval.Added || old.Source == eval.Proposed) {
		// What no run found stays marked as such, whether the reviewer
		// entered it or a model proposed it.
		source = eval.Added
	}
	c.gold.Set(req.Item, req.Verdict, source)
	return c.view(), c.gold.Save(s.Gold)
}

func (s *Server) attribute(r *http.Request) (any, error) {
	var req struct {
		Item      eval.Item `json:"item"`
		Attribute string    `json:"attribute"`
		Wrong     bool      `json:"wrong"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return nil, badRequest("the request is not valid JSON")
	}
	c, err := s.load(r)
	if err != nil {
		return nil, err
	}
	if _, ok := c.gold.Judgment(req.Item); !ok {
		return nil, badRequest("judge the value before its attributes")
	}
	c.gold.SetAttribute(req.Item, req.Attribute, req.Wrong)
	return c.view(), c.gold.Save(s.Gold)
}

// add enters an item that no run found, as right.
func (s *Server) add(r *http.Request) (any, error) {
	var req struct {
		Item eval.Item `json:"item"`
		// Start and End are where the reviewer selected the value.
		Start int `json:"start"`
		End   int `json:"end"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return nil, badRequest("the request is not valid JSON")
	}
	c, err := s.load(r)
	if err != nil {
		return nil, err
	}

	in := req.Item
	trim := strings.TrimSpace
	it := eval.Item{Kind: in.Kind, Subject: trim(in.Subject)}
	if it.Subject == "" {
		return nil, badRequest("name the subject")
	}
	switch in.Kind {
	case eval.Name:
		if !c.text.Contains(it.Subject) {
			return nil, badRequest("the chapter does not hold that name")
		}
	case eval.Alias:
		if it.Object = trim(in.Object); it.Object == "" || textmatch.Normalize(it.Object) == textmatch.Normalize(it.Subject) {
			return nil, badRequest("give two different names")
		}
	case eval.Link:
		it.Type, it.Object, it.Time = in.Type, trim(in.Object), in.Time
		if !slices.Contains(eval.LinkTypes, it.Type) || it.Object == "" || !slices.Contains(eval.Times, it.Time) {
			return nil, badRequest("a link needs a type, an object and a time")
		}
		if it.Type == "combat" {
			if it.Value = in.Value; !slices.Contains(eval.Outcomes, it.Value) {
				return nil, badRequest("a fight needs an outcome")
			}
		}
	case eval.Value:
		it.Attribute, it.Value, it.Change, it.Time = trim(in.Attribute), trim(in.Value), in.Change, in.Time
		if it.Attribute == "" || it.Value == "" || !slices.Contains(eval.Changes, it.Change) || !slices.Contains(eval.Times, it.Time) {
			return nil, badRequest("a value needs an attribute, the value, and whether it is absolute and current")
		}
		units := newUnits(c.text.Original)
		span := c.text.NormSpan(units.toByte(req.Start), units.toByte(req.End))
		if span.Start >= span.End {
			return nil, badRequest("select the value in the chapter text first")
		}
		it.At, it.Len = eval.Anchor(c.text, span)
	default:
		return nil, badRequest("unknown kind of item")
	}

	if old, ok := c.gold.Judgment(it); ok && old.Verdict == eval.Right {
		return nil, badRequest("the answer key already holds this item")
	}
	c.gold.Set(it, eval.Right, eval.Added)
	return c.view(), c.gold.Save(s.Gold)
}

// units converts between byte offsets of a string and offsets in UTF-16
// code units.
type units struct {
	at []int // at[b] is the UTF-16 offset of the character that holds byte b
}

func newUnits(s string) units {
	at := make([]int, len(s)+1)
	n := 0
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		for k := range size {
			at[i+k] = n
		}
		i += size
		if n++; r >= 0x10000 {
			n++ // a surrogate pair
		}
	}
	at[len(s)] = n
	return units{at}
}

func (u units) fromByte(b int) int {
	return u.at[min(max(b, 0), len(u.at)-1)]
}

func (u units) toByte(unit int) int {
	return min(sort.SearchInts(u.at, unit), len(u.at)-1)
}

// Check reports what stops a review before it starts: a chapter that is not
// imported, or one for which no run has a result.
func (s *Server) Check() error {
	for _, number := range s.Numbers {
		c, err := s.loadNumber(number)
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("chapter %d is not imported: %s is missing", number, corpus.Path(s.Chapters, number))
		}
		if err != nil {
			return err
		}
		if len(c.runs) == 0 && len(c.gold.Judgments) == 0 {
			return fmt.Errorf("no run has a result for chapter %d", number)
		}
	}
	return nil
}
