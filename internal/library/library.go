// Package library keeps the database in step with the files that it is made
// of: the results of an extraction and what people corrected in them.
package library

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"overgeared-codex/internal/codex"
	"overgeared-codex/internal/corpus"
	"overgeared-codex/internal/corrections"
	"overgeared-codex/internal/jsonfile"
	"overgeared-codex/internal/names"
	"overgeared-codex/internal/novel"
	"overgeared-codex/internal/store"
)

// Library is a database with its files. The files count: a build makes the
// database from them.
type Library struct {
	*store.Store
	origin store.Origin
	// mu keeps two changes to a file apart.
	mu sync.Mutex
}

// ErrNoFiles is returned for a change to a database that comes from no results.
var ErrNoFiles = errors.New("the database does not say which results it comes from, make it again with the build command")

// Of returns the library of a database.
func Of(ctx context.Context, s *store.Store) (*Library, error) {
	origin, err := s.Origin(ctx)
	return &Library{Store: s, origin: origin}, err
}

// Origin returns the directories of the files. They are empty for a database
// that has none, such as the demo.
func (l *Library) Origin() store.Origin { return l.origin }

func (l *Library) dir() corrections.Dir { return corrections.Dir(l.origin.Corrections) }

// Built says what a build did with the corrections.
type Built struct {
	// Applied and Settled count the corrections that changed something and
	// those that the results made superfluous.
	Applied, Settled int
	// Stale are the chapters with corrections that fit nothing any more.
	Stale []int
	// Exported is true if the decisions in the database went to a new file.
	Exported bool
}

// Build fills the database with the results of the chapters. The decisions
// about names come from their file. If there is none, the decisions that the
// database holds make one.
func Build(ctx context.Context, s *store.Store, origin store.Origin, numbers []int) ([]novel.Extraction, Built, error) {
	l := &Library{Store: s, origin: origin}
	var built Built
	var all []novel.Extraction
	for _, n := range numbers {
		a, _, err := l.applied(n)
		if err != nil {
			return nil, built, err
		}
		all = append(all, a.Extraction)
		for _, fixes := range [][]int{a.EntityFix, a.EventFix} {
			for _, k := range fixes {
				if k >= 0 {
					built.Applied++
				}
			}
		}
		built.Settled += a.Settled
		if len(a.StaleEntities)+len(a.StaleEvents) > 0 {
			built.Stale = append(built.Stale, n)
		}
	}
	if err := s.Build(ctx, origin, all); err != nil {
		return nil, built, err
	}

	decided, found, err := l.dir().LoadNames()
	if err != nil {
		return nil, built, err
	}
	if found {
		return all, built, s.SetNames(ctx, decided.Decisions, decided.Narrators, decided.Kinds, decided.Sortings)
	}
	if decided, err = l.inDatabase(ctx); err != nil || len(decided.Decisions)+len(decided.Narrators)+len(decided.Kinds)+len(decided.Sortings) == 0 {
		return all, built, err
	}
	built.Exported = true
	return all, built, l.dir().SaveNames(decided)
}

func (l *Library) inDatabase(ctx context.Context) (corrections.Names, error) {
	decisions, err := l.Store.Decisions(ctx)
	if err != nil {
		return corrections.Names{}, err
	}
	narrators, err := l.Store.Narrators(ctx)
	if err != nil {
		return corrections.Names{}, err
	}
	kinds, err := l.Store.Kinds(ctx)
	if err != nil {
		return corrections.Names{}, err
	}
	sortings, err := l.Store.Sortings(ctx)
	return corrections.Names{Decisions: decisions, Narrators: narrators, Kinds: kinds, Sortings: sortings}, err
}

// changeNames applies a change to the file of the names. A database without
// files has none.
func (l *Library) changeNames(ctx context.Context, change func(*corrections.Names)) error {
	if l.origin.Corrections == "" {
		return nil
	}
	decided, found, err := l.dir().LoadNames()
	if err == nil && !found {
		decided, err = l.inDatabase(ctx)
	}
	if err != nil {
		return err
	}
	change(&decided)
	return l.dir().SaveNames(decided)
}

// Decide stores decisions about names.
func (l *Library) Decide(ctx context.Context, decisions ...names.Decision) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.changeNames(ctx, func(n *corrections.Names) { n.Decide(decisions...) }); err != nil {
		return err
	}
	return l.Store.Decide(ctx, decisions...)
}

// Forget takes a decision back.
func (l *Library) Forget(ctx context.Context, pair names.Pair) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.changeNames(ctx, func(n *corrections.Names) { n.Forget(pair) }); err != nil {
		return err
	}
	return l.Store.Forget(ctx, pair)
}

// SetNarrator stores who tells the chapters. The zero Name takes back what was
// stored.
func (l *Library) SetNarrator(ctx context.Context, id names.Name, chapters []int) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.changeNames(ctx, func(n *corrections.Names) { n.SetNarrator(id, chapters) }); err != nil {
		return err
	}
	return l.Store.SetNarrator(ctx, id, chapters)
}

// SetKind stores what kind of thing a name stands for. An empty kind takes back
// what was stored.
func (l *Library) SetKind(ctx context.Context, f names.Filing) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.changeNames(ctx, func(n *corrections.Names) { n.SetKind(f) }); err != nil {
		return err
	}
	return l.Store.SetKind(ctx, f)
}

// Sort stores sorts, races and factions of names, as names.Sort puts them among
// the earlier ones.
func (l *Library) Sort(ctx context.Context, sortings ...names.Sorting) error {
	return l.changeSortings(ctx, func(all []names.Sorting) []names.Sorting { return names.Sort(all, sortings...) })
}

// Unsort takes back what was stored about a field of the names.
func (l *Library) Unsort(ctx context.Context, field string, of ...names.Name) error {
	return l.changeSortings(ctx, func(all []names.Sorting) []names.Sorting { return names.Unsort(all, field, of...) })
}

// Link stores a statement about what an entity is inside of, as names.Put puts
// it among the earlier ones.
func (l *Library) Link(ctx context.Context, s names.Sorting) error {
	return l.changeSortings(ctx, func(all []names.Sorting) []names.Sorting { return names.Put(all, s) })
}

// Unlink takes back a statement that Link stored.
func (l *Library) Unlink(ctx context.Context, s names.Sorting) error {
	return l.changeSortings(ctx, func(all []names.Sorting) []names.Sorting { return names.Drop(all, s) })
}

func (l *Library) changeSortings(ctx context.Context, change func([]names.Sorting) []names.Sorting) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.changeNames(ctx, func(n *corrections.Names) { n.Sortings = change(n.Sortings) }); err != nil {
		return err
	}
	all, err := l.Store.Sortings(ctx)
	if err != nil {
		return err
	}
	return l.Store.SetSortings(ctx, change(all))
}

// applied returns the result of a chapter with its corrections, and these.
func (l *Library) applied(n int) (corrections.Applied, corrections.Chapter, error) {
	var x novel.Extraction
	if err := jsonfile.Read(corpus.Path(l.origin.Results, n), &x); err != nil {
		return corrections.Applied{}, corrections.Chapter{}, err
	}
	c := corrections.Chapter{Chapter: n}
	if l.origin.Corrections != "" {
		var err error
		if c, err = l.dir().Load(n); err != nil {
			return corrections.Applied{}, c, err
		}
	}
	return corrections.Apply(x, c), c, nil
}

// change applies a change to the corrections of a chapter and loads the
// chapter again.
func (l *Library) change(ctx context.Context, n int, change func(corrections.Applied, *corrections.Chapter) error) error {
	if l.origin.Results == "" || l.origin.Corrections == "" {
		return ErrNoFiles
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	a, c, err := l.applied(n)
	if err != nil {
		return err
	}
	if err := change(a, &c); err != nil {
		return err
	}
	if err := l.dir().Save(c); err != nil {
		return err
	}
	if a, _, err = l.applied(n); err != nil {
		return err
	}
	return l.Replace(ctx, a.Extraction)
}

// place returns where in the list the entity or event with the number is.
func place(ids []int64, id int64) (int, error) {
	if i := slices.Index(ids, id); i >= 0 {
		return i, nil
	}
	return 0, corrections.ErrGone
}

// Event returns an event as it is, with the note of its correction.
func (l *Library) Event(id int64) (novel.CheckedEvent, string, error) {
	a, c, err := l.applied(codex.Chapter(id))
	if err != nil {
		return novel.CheckedEvent{}, "", err
	}
	i, err := place(codex.EventIDs(a.Extraction), id)
	if err != nil {
		return novel.CheckedEvent{}, "", err
	}
	note := ""
	if k := a.EventFix[i]; k >= 0 {
		note = c.Events[k].Note
	}
	return a.Events[i], note, nil
}

// Entity returns an entity as it is, with the note of its correction.
func (l *Library) Entity(id int64) (novel.CheckedEntity, string, error) {
	a, c, err := l.applied(codex.Chapter(id))
	if err != nil {
		return novel.CheckedEntity{}, "", err
	}
	i, err := place(codex.EntityIDs(a.Extraction), id)
	if err != nil {
		return novel.CheckedEntity{}, "", err
	}
	note := ""
	if k := a.EntityFix[i]; k >= 0 {
		note = c.Entities[k].Note
	}
	return a.Entities[i], note, nil
}

// CorrectEvent says what an event should be. A nil event should not be there.
func (l *Library) CorrectEvent(ctx context.Context, id int64, now *novel.Event, note string) error {
	return l.change(ctx, codex.Chapter(id), func(a corrections.Applied, c *corrections.Chapter) error {
		i, err := place(codex.EventIDs(a.Extraction), id)
		if err != nil {
			return err
		}
		k := a.EventFix[i]
		switch {
		case k < 0:
			c.Events = append(c.Events, corrections.EventFix{Was: &a.Raw.Events[i].Event, Now: now, Note: note})
		case c.Events[k].Was == nil && now == nil:
			c.Events = slices.Delete(c.Events, k, k+1)
		default:
			c.Events[k].Now, c.Events[k].Note = now, note
		}
		return nil
	})
}

// AddEvent adds an event that the result of a chapter lacks.
func (l *Library) AddEvent(ctx context.Context, chapter int, now novel.Event, note string) error {
	return l.change(ctx, chapter, func(_ corrections.Applied, c *corrections.Chapter) error {
		c.Events = append(c.Events, corrections.EventFix{Now: &now, Note: note})
		return nil
	})
}

// CorrectEntity says what an entity of a chapter should be, and which entity
// of the novel it is if its name does not tell. A nil entity should not be
// there.
func (l *Library) CorrectEntity(ctx context.Context, id int64, now *novel.Entity, is, isKind, note string) error {
	return l.change(ctx, codex.Chapter(id), func(a corrections.Applied, c *corrections.Chapter) error {
		i, err := place(codex.EntityIDs(a.Extraction), id)
		if err != nil {
			return err
		}
		k := a.EntityFix[i]
		switch {
		case k < 0:
			c.Entities = append(c.Entities, corrections.EntityFix{Was: &a.Raw.Entities[i].Entity, Now: now, Is: is, IsKind: isKind, Note: note})
		case c.Entities[k].Was == nil && now == nil:
			c.Entities = slices.Delete(c.Entities, k, k+1)
		default:
			f := &c.Entities[k]
			f.Now, f.Is, f.IsKind, f.Note = now, is, isKind, note
		}
		return nil
	})
}

// AddEntity adds an entity that the result of a chapter does not list.
func (l *Library) AddEntity(ctx context.Context, chapter int, now novel.Entity, note string) error {
	return l.change(ctx, chapter, func(_ corrections.Applied, c *corrections.Chapter) error {
		c.Entities = append(c.Entities, corrections.EntityFix{Now: &now, Note: note})
		return nil
	})
}

// Corrections returns the corrections of the chapters up to upto, the latest
// chapter first.
func (l *Library) Corrections(upto int) ([]corrections.Correction, error) {
	if l.origin.Results == "" || l.origin.Corrections == "" {
		return nil, nil
	}
	numbers, err := l.dir().Chapters()
	if err != nil {
		return nil, err
	}
	var all []corrections.Correction
	for _, n := range slices.Backward(numbers) {
		if n > upto {
			continue
		}
		a, c, err := l.applied(n)
		if err != nil {
			return nil, fmt.Errorf("corrections of chapter %d: %w", n, err)
		}
		entities, events := codex.EntityIDs(a.Extraction), codex.EventIDs(a.Extraction)
		for k, f := range c.Entities {
			all = append(all, corrections.Correction{Chapter: n, Of: corrections.OfEntity, Number: k, ID: made(a.EntityFix, entities, k),
				WasEntity: f.Was, NowEntity: f.Now, Is: f.Is, Note: f.Note, Stale: slices.Contains(a.StaleEntities, k)})
		}
		for k, f := range c.Events {
			all = append(all, corrections.Correction{Chapter: n, Of: corrections.OfEvent, Number: k, ID: made(a.EventFix, events, k),
				WasEvent: f.Was, NowEvent: f.Now, Note: f.Note, Stale: slices.Contains(a.StaleEvents, k)})
		}
	}
	return all, nil
}

func made(fixes []int, ids []int64, k int) int64 {
	if i := slices.Index(fixes, k); i >= 0 {
		return ids[i]
	}
	return 0
}

// Undo removes a correction, so that the result counts again.
func (l *Library) Undo(ctx context.Context, chapter int, of string, number int) error {
	return l.change(ctx, chapter, func(_ corrections.Applied, c *corrections.Chapter) error {
		switch {
		case of == corrections.OfEvent && number >= 0 && number < len(c.Events):
			c.Events = slices.Delete(c.Events, number, number+1)
		case of == corrections.OfEntity && number >= 0 && number < len(c.Entities):
			c.Entities = slices.Delete(c.Entities, number, number+1)
		default:
			return corrections.ErrGone
		}
		return nil
	})
}
