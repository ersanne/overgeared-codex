package site

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"

	"overgeared-codex/internal/companion"
)

// Pages answers the requests of one reader.
type Pages struct {
	*Library
	// Base is the path that the site is under, such as "/codex", or empty.
	Base    string
	handler http.Handler
}

// NewPages returns the pages of a library for a site under base.
func NewPages(l *Library, base string) *Pages {
	return &Pages{Library: l, Base: base, handler: (&companion.Server{Source: l, Quoteless: true, Fixed: true}).Handler()}
}

// Reader is what the browser keeps about its reader.
type Reader struct {
	// Bookmark is the last chapter that they have read, or 0.
	Bookmark int
	// Follow is whom the timeline follows, as the cookie of the companion has
	// it, or empty.
	Follow string
}

// Answer is what the browser gets.
type Answer struct {
	Status int
	Header http.Header
	Body   []byte
	// Reader differs from the one of the request if that changed it.
	Reader Reader
}

// Get answers a request for an address below the base, with the form that it
// sends if post is true.
func (p *Pages) Get(address string, post bool, form string, reader Reader) (Answer, error) {
	u, err := url.Parse(address)
	if err != nil {
		return Answer{}, err
	}
	path := "/" + strings.TrimPrefix(strings.TrimPrefix(u.Path, p.Base), "/")
	target := (&url.URL{Path: path, RawQuery: u.RawQuery}).String()
	method := http.MethodGet
	if post {
		method = http.MethodPost
	}
	r, err := http.NewRequest(method, target, strings.NewReader(form))
	if err != nil {
		return Answer{}, err
	}
	if post {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if reader.Bookmark > 0 {
		r.AddCookie(&http.Cookie{Name: companion.BookmarkCookie, Value: strconv.Itoa(reader.Bookmark)})
	}
	if reader.Follow != "" {
		r.AddCookie(&http.Cookie{Name: companion.FollowCookie, Value: reader.Follow})
	}

	w := httptest.NewRecorder()
	p.handler.ServeHTTP(w, r)
	a := Answer{Status: w.Code, Header: w.Header(), Body: w.Body.Bytes(), Reader: reader}
	for _, c := range w.Result().Cookies() {
		switch c.Name {
		case companion.BookmarkCookie:
			if n, err := strconv.Atoi(c.Value); err == nil {
				a.Reader.Bookmark = n
			}
		case companion.FollowCookie:
			a.Reader.Follow = c.Value
		}
	}
	a.Header.Del("Set-Cookie")
	if to := a.Header.Get("Location"); strings.HasPrefix(to, "/") {
		a.Header.Set("Location", p.Base+to)
	}
	if strings.HasPrefix(a.Header.Get("Content-Type"), "text/html") {
		a.Body = p.placed(a.Body)
	}
	return a, nil
}

// placed puts the base before the addresses of a page, tells it to the scripts
// and adds the script that every page of the site needs. Text cannot look like
// an attribute, because a quote in it is escaped.
func (p *Pages) placed(page []byte) []byte {
	for _, attribute := range []string{"href", "action", "src"} {
		page = bytes.ReplaceAll(page, []byte(` `+attribute+`="/`), []byte(` `+attribute+`="`+p.Base+`/`))
	}
	page = bytes.Replace(page, []byte("<html "), []byte(`<html data-base="`+p.Base+`" `), 1)
	return bytes.Replace(page, []byte("</head>"), []byte(`<script src="`+p.Base+`/awake.js" defer></script>`+"\n</head>"), 1)
}
