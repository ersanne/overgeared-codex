// Package site serves the pages of the companion from files, without a server
// of its own. The files hold the facts that the chapters state, without any
// sentences, and the program that makes the pages, which runs in the reader's browser.
//
// All chapters are in the files, and the bookmark only hides the later ones.
package site

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"

	"overgeared-codex/internal/codex"
	"overgeared-codex/internal/names"
)

// Index is the file that is read first. It says which file holds what.
type Index struct {
	// Chapters are the numbers of the chapters that have results.
	Chapters []int  `json:"chapters"`
	Parts    []Part `json:"parts"`

	Decisions []names.Decision   `json:"decisions"`
	Narrators map[int]names.Name `json:"narrators"`
	Kinds     []names.Filing     `json:"kinds,omitempty"`
	Sortings  []names.Sorting    `json:"sortings,omitempty"`
}

// Part is a file with the chapters First to Last.
type Part struct {
	First int    `json:"first"`
	Last  int    `json:"last"`
	File  string `json:"file"`
}

// partContent is what the file of a Part holds.
type partContent struct {
	Listed []codex.Listed `json:"listed"`
	Events []codex.Event  `json:"events"`
}

// chaptersPerPart keeps a reader who is early in the novel from loading all
// of it.
const chaptersPerPart = 100

// Split returns the files for a codex: the index, and the content of each part
// under its name. Quotes and sentences stay out, and so do the reasons of the
// decisions, which can quote a chapter.
func Split(chapters []int, c *codex.Codex) (Index, map[string][]byte, error) {
	index := Index{Chapters: chapters, Narrators: map[int]names.Name{}}
	last := slices.Max(chapters)
	later := laterNames(c, last)
	for n, id := range c.Narrators {
		if n <= last && !later[id] {
			index.Narrators[n] = id
		}
	}
	c = c.Upto(last)
	c.Listed = slices.Clone(c.Listed)
	for i, l := range c.Listed {
		if l.Is != "" && later[names.Of(l.Is, cmp.Or(l.IsKind, l.Kind))] {
			c.Listed[i].Is, c.Listed[i].IsKind = "", ""
		}
	}
	held := heldBy(c, last)
	index.Decisions = known(c.Decisions, held, last)
	for _, f := range c.Kinds {
		if held[f.Name] {
			index.Kinds = append(index.Kinds, f)
		}
	}
	keys := map[string]bool{}
	for name := range held {
		keys[name.Key] = true
	}
	for _, s := range c.Sortings {
		// A link to something of a later chapter would give its name away.
		if names.IsLink(s.Field) && !keys[names.Of(s.Value, "place").Key] {
			continue
		}
		if held[s.Name] && s.From <= last {
			index.Sortings = append(index.Sortings, s)
		}
	}
	c = facts(c, last)
	contents := map[string]partContent{}
	partOf := func(chapter int) Part {
		first := (chapter-1)/chaptersPerPart*chaptersPerPart + 1
		return Part{First: first, Last: first + chaptersPerPart - 1, File: fmt.Sprintf("chapters-%04d.json.gz", first)}
	}
	for _, n := range chapters {
		if p := partOf(n); !slices.Contains(index.Parts, p) {
			index.Parts = append(index.Parts, p)
			contents[p.File] = partContent{}
		}
	}
	for _, l := range c.Listed {
		content := contents[partOf(l.Chapter).File]
		content.Listed = append(content.Listed, l)
		contents[partOf(l.Chapter).File] = content
	}
	for _, e := range c.Events {
		content := contents[partOf(e.Chapter).File]
		content.Events = append(content.Events, e)
		contents[partOf(e.Chapter).File] = content
	}
	files := map[string][]byte{}
	for name, content := range contents {
		packed, err := pack(content)
		if err != nil {
			return Index{}, nil, err
		}
		files[name] = packed
	}
	return index, files, nil
}

// laterNames returns the names that chapters after last use and none
// up to it does. A person can have given one to somebody in an earlier chapter.
func laterNames(c *codex.Codex, last int) map[names.Name]bool {
	first := map[names.Name]int{}
	for _, l := range c.Listed {
		for _, name := range append([]string{l.Name}, l.Aliases...) {
			key := names.Of(name, l.Kind)
			if at, ok := first[key]; !ok || l.Chapter < at {
				first[key] = l.Chapter
			}
		}
	}
	later := map[names.Name]bool{}
	for name, chapter := range first {
		later[name] = chapter > last
	}
	return later
}

// heldBy returns the names that the chapters up to last hold. What was decided
// about the others would give them away.
func heldBy(c *codex.Codex, last int) map[names.Name]bool {
	held := map[names.Name]bool{}
	for _, m := range c.Mentions() {
		if m.Named && m.Chapter <= last {
			held[names.Of(m.Name, m.Kind)] = true
		}
	}
	return held
}

// known returns the decisions about the names that are held, as far as they
// count by chapter last.
func known(all []names.Decision, held map[names.Name]bool, last int) []names.Decision {
	var decisions []names.Decision
	for _, d := range all {
		if held[d.A] && held[d.B] && d.From <= last {
			d.Reason, d.Seen, d.Model = "", 0, ""
			decisions = append(decisions, d)
		}
	}
	return decisions
}

// pack returns v as compressed JSON.
func pack(v any) ([]byte, error) {
	text, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return compress(text)
}

func compress(content []byte) ([]byte, error) {
	var b bytes.Buffer
	w, err := gzip.NewWriterLevel(&b, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(content); err != nil {
		return nil, err
	}
	err = w.Close()
	return b.Bytes(), err
}

// unpack reads what pack wrote. A server can have undone the compression
// already.
func unpack(content []byte, v any) error {
	if bytes.HasPrefix(content, []byte{0x1f, 0x8b}) {
		r, err := gzip.NewReader(bytes.NewReader(content))
		if err != nil {
			return err
		}
		if content, err = io.ReadAll(r); err != nil {
			return err
		}
	}
	return json.Unmarshal(content, v)
}

// Library is a companion.Source on the files that were loaded so far.
type Library struct {
	index  Index
	loaded int // how many parts, in their order
	codex  codex.Codex
}

// Open returns the library that the content of an index file describes.
func Open(index []byte) (*Library, error) {
	l := &Library{}
	if err := unpack(index, &l.index); err != nil {
		return nil, fmt.Errorf("read the index: %w", err)
	}
	l.codex.Decisions, l.codex.Narrators, l.codex.Kinds = l.index.Decisions, l.index.Narrators, l.index.Kinds
	l.codex.Sortings = l.index.Sortings
	return l, nil
}

// Missing returns the files that a reader of chapter upto still needs, in the
// order in which to load them.
func (l *Library) Missing(upto int) []string {
	files := []string{}
	for _, p := range l.index.Parts[l.loaded:] {
		if p.First <= upto {
			files = append(files, p.File)
		}
	}
	return files
}

// Load takes the content of the next part.
func (l *Library) Load(name string, content []byte) error {
	if l.loaded == len(l.index.Parts) || l.index.Parts[l.loaded].File != name {
		return fmt.Errorf("%s is not the next part", name)
	}
	var part partContent
	if err := unpack(content, &part); err != nil {
		return fmt.Errorf("read %s: %w", name, err)
	}
	l.codex.Listed = append(l.codex.Listed, part.Listed...)
	l.codex.Events = append(l.codex.Events, part.Events...)
	l.loaded++
	return nil
}

// Chapters returns the numbers of the chapters that have results.
func (l *Library) Chapters(context.Context) ([]int, error) { return l.index.Chapters, nil }

// Read returns what the chapters up to upto say.
func (l *Library) Read(_ context.Context, upto int) (*codex.Codex, error) {
	if missing := l.Missing(upto); len(missing) > 0 {
		return nil, fmt.Errorf("%s is not loaded", missing[0])
	}
	return l.codex.Upto(upto), nil
}
