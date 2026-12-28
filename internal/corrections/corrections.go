// Package corrections keeps what people correct in the results: one JSON file
// for each chapter, and one for the names. The results themselves are never
// edited, so that a chapter can be extracted again and keep its corrections.
package corrections

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"overgeared-codex/internal/corpus"
	"overgeared-codex/internal/jsonfile"
	"overgeared-codex/internal/novel"
	"overgeared-codex/internal/textmatch"
)

// Dir is the directory of the files.
type Dir string

// Chapter is what a person corrected in the result of one chapter.
type Chapter struct {
	Chapter  int         `json:"chapter"`
	Entities []EntityFix `json:"entities,omitempty"`
	Events   []EventFix  `json:"events,omitempty"`
}

// EntityFix corrects an entity that a chapter lists.
type EntityFix struct {
	// Was is the entity as the result has it, or nil for one that it lacks.
	Was *novel.Entity `json:"was,omitempty"`
	// Now is the entity as it should be, or nil for one that should not be
	// there.
	Now *novel.Entity `json:"now,omitempty"`
	// Is is the name of the entity that this one is, for one that its chapter
	// does not name or one that shares its name with another. IsKind is the
	// kind of that entity.
	Is     string `json:"is,omitempty"`
	IsKind string `json:"is_kind,omitempty"`
	Note   string `json:"note,omitempty"`
}

// EventFix corrects an event, in the same way.
type EventFix struct {
	Was  *novel.Event `json:"was,omitempty"`
	Now  *novel.Event `json:"now,omitempty"`
	Note string       `json:"note,omitempty"`
}

// Load returns the corrections of chapter n, which are empty if there is no
// file.
func (d Dir) Load(n int) (Chapter, error) {
	c := Chapter{Chapter: n}
	err := jsonfile.Read(corpus.Path(string(d), n), &c)
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	return c, err
}

// Save stores the corrections of a chapter. It removes the file once there are
// none.
func (d Dir) Save(c Chapter) error {
	path := corpus.Path(string(d), c.Chapter)
	if len(c.Entities) > 0 || len(c.Events) > 0 {
		return jsonfile.Write(path, c)
	}
	if err := os.Remove(path); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Chapters returns the numbers of the chapters with corrections.
func (d Dir) Chapters() ([]int, error) {
	files, err := filepath.Glob(filepath.Join(string(d), "*.json"))
	var numbers []int
	for _, file := range files {
		if n, err := strconv.Atoi(strings.TrimSuffix(filepath.Base(file), ".json")); err == nil {
			numbers = append(numbers, n)
		}
	}
	slices.Sort(numbers)
	return numbers, err
}

// Applied is a result with its corrections.
type Applied struct {
	novel.Extraction
	// Raw is the result without them. What it holds is at the same place in
	// both.
	Raw novel.Extraction
	// Entities and Events of the Extraction have the number of the correction
	// that made them what they are here, or -1.
	EntityFix, EventFix []int
	// StaleEntities and StaleEvents are the numbers of the corrections that
	// fit nothing in the result, as after another extraction. Settled counts
	// those that the result has made superfluous.
	StaleEntities, StaleEvents []int
	Settled                    int
}

// Apply corrects a result. What a person takes out stays in the lists and is
// marked as dropped, and what they add is at the end. A correction that changes
// nothing says that a person found the result right: it clears what the checks
// say, and what it is about does not count as corrected.
func Apply(x novel.Extraction, c Chapter) Applied {
	a := Applied{Extraction: x, Raw: x}
	a.Entities, a.Events = slices.Clone(x.Entities), slices.Clone(x.Events)
	a.EntityFix, a.EventFix = unfixed(len(a.Entities)), unfixed(len(a.Events))

	for k, fix := range c.Events {
		if fix.Was == nil {
			continue
		}
		i := a.findEvent(*fix.Was)
		switch {
		case i < 0 && (fix.Now == nil || a.hasEvent(*fix.Now)):
			a.Settled++
		case i < 0:
			a.StaleEvents = append(a.StaleEvents, k)
		default:
			a.EventFix[i] = k
			if fix.Now == nil {
				a.Events[i].Dropped = true
				continue
			}
			a.Events[i] = novel.CheckedEvent{Event: *fix.Now, Mark: novel.Mark{Corrected: !same(*fix.Was, *fix.Now)}}
		}
	}
	for k, fix := range c.Events {
		if fix.Was != nil || fix.Now == nil {
			continue
		}
		if a.hasEvent(*fix.Now) {
			a.Settled++
			continue
		}
		a.Events = append(a.Events, novel.CheckedEvent{Event: *fix.Now, Mark: novel.Mark{Corrected: true, Added: true}})
		a.EventFix = append(a.EventFix, k)
	}

	for k, fix := range c.Entities {
		if fix.Was == nil {
			continue
		}
		i := a.findEntity(*fix.Was)
		switch {
		case i < 0 && (fix.Now == nil || a.hasEntity(*fix.Now) && fix.Is == ""):
			a.Settled++
		case i < 0:
			a.StaleEntities = append(a.StaleEntities, k)
		default:
			a.EntityFix[i] = k
			if fix.Now == nil {
				a.Entities[i].Dropped = true
				continue
			}
			a.rename(a.Entities[i].Name, fix.Now.Name, c)
			a.Entities[i] = novel.CheckedEntity{Entity: *fix.Now, Is: fix.Is, IsKind: fix.IsKind, Mark: novel.Mark{Corrected: fix.Is != "" || !same(*fix.Was, *fix.Now)}}
		}
	}
	for k, fix := range c.Entities {
		if fix.Was != nil || fix.Now == nil {
			continue
		}
		if a.hasEntity(*fix.Now) {
			a.Settled++
			continue
		}
		a.Entities = append(a.Entities, novel.CheckedEntity{Entity: *fix.Now, Is: fix.Is, IsKind: fix.IsKind, Mark: novel.Mark{Corrected: true, Added: true}})
		a.EntityFix = append(a.EntityFix, k)
	}
	return a
}

func unfixed(n int) []int {
	all := make([]int, n)
	for i := range all {
		all[i] = -1
	}
	return all
}

func same(a, b any) bool {
	x, errX := json.Marshal(a)
	y, errY := json.Marshal(b)
	return errX == nil && errY == nil && string(x) == string(y)
}

// findEvent returns the place of the event that a correction is about, or -1.
// Another extraction can quote or describe the same fact in other words, so the
// event with the same names and the same quote or values counts, if it is the
// only one.
func (a *Applied) findEvent(was novel.Event) int {
	return best(len(a.Events), func(i int) int {
		e := a.Events[i].Event
		if a.EventFix[i] >= 0 || e.Type != was.Type || !equal(e.Subject, was.Subject) || !equal(e.Object, was.Object) || !equal(e.Owner, was.Owner) {
			return 0
		}
		quote, values := equal(e.Evidence, was.Evidence), len(was.Values) > 0 && same(plainValues(e.Values), plainValues(was.Values))
		switch {
		case same(e, was):
			return 4
		case quote && values:
			return 3
		case quote:
			return 2
		case values:
			return 1
		}
		return 0
	})
}

// plainValues leaves out how the values are filed.
func plainValues(values []novel.Value) [][2]string {
	var all [][2]string
	for _, v := range values {
		all = append(all, [2]string{textmatch.Normalize(v.Attribute), textmatch.Normalize(v.Value)})
	}
	return all
}

func (a *Applied) findEntity(was novel.Entity) int {
	return best(len(a.Entities), func(i int) int {
		e := a.Entities[i].Entity
		switch {
		case a.EntityFix[i] >= 0 || !equal(e.Name, was.Name):
			return 0
		case same(e, was):
			return 3
		case e.Kind == was.Kind:
			return 2
		}
		return 1
	})
}

// best returns the first place with the highest score above 0, or -1. Below the
// score of something that is entirely the same, a tie fits none.
func best(n int, score func(i int) int) int {
	at, high, tied := -1, 0, false
	for i := range n {
		switch s := score(i); {
		case s > high:
			at, high, tied = i, s, false
		case s > 0 && s == high:
			tied = true
		}
	}
	if tied && high < 3 {
		return -1
	}
	return at
}

func (a *Applied) hasEvent(now novel.Event) bool {
	return slices.ContainsFunc(a.Events, func(e novel.CheckedEvent) bool {
		return !e.Dropped && e.Type == now.Type && equal(e.Subject, now.Subject) && equal(e.Object, now.Object) && equal(e.Owner, now.Owner) &&
			e.Change == now.Change && equal(e.Label, now.Label) && equal(e.Evidence, now.Evidence) && same(e.Values, now.Values)
	})
}

func (a *Applied) hasEntity(now novel.Entity) bool {
	return slices.ContainsFunc(a.Entities, func(e novel.CheckedEntity) bool {
		return !e.Dropped && equal(e.Name, now.Name) && e.Kind == now.Kind
	})
}

func equal(a, b string) bool { return textmatch.Normalize(a) == textmatch.Normalize(b) }

// rename makes the events follow an entity whose name is corrected. A name that
// a correction wrote into an event stays if the correction of another entity
// gives that one the same name: then the event means the other.
func (a *Applied) rename(from, to string, c Chapter) {
	if from == to {
		return
	}
	shared := slices.ContainsFunc(c.Entities, func(fix EntityFix) bool { return fix.Now != nil && equal(fix.Now.Name, from) })
	for i := range a.Events {
		written := func(func(*novel.Event) *string) bool { return false }
		if k := a.EventFix[i]; k >= 0 && shared {
			was := c.Events[k].Was
			written = func(name func(*novel.Event) *string) bool { return was == nil || !equal(*name(was), from) }
		}
		for _, name := range eventNames {
			if at := name(&a.Events[i].Event); *at != "" && equal(*at, from) && !written(name) {
				*at = to
			}
		}
	}
}

// eventNames are the fields of an event that hold the name of an entity.
var eventNames = []func(*novel.Event) *string{
	func(e *novel.Event) *string { return &e.Subject },
	func(e *novel.Event) *string { return &e.Object },
	func(e *novel.Event) *string { return &e.Owner },
	func(e *novel.Event) *string { return &e.Speaker },
}
