package store

import (
	"context"
	"database/sql"
	"strings"

	"overgeared-codex/internal/codex"
	"overgeared-codex/internal/names"
	"overgeared-codex/internal/novel"
)

// Read returns what the chapters up to upto say, with all decisions about
// names. Later chapters have no part in it.
func (s *Store) Read(ctx context.Context, upto int) (*codex.Codex, error) {
	c := &codex.Codex{}
	var err error
	if c.Listed, err = s.listed(ctx, upto); err != nil {
		return nil, err
	}
	if c.Events, err = s.events(ctx, upto); err != nil {
		return nil, err
	}
	if c.Decisions, err = s.Decisions(ctx); err != nil {
		return nil, err
	}
	if c.Narrators, err = s.Narrators(ctx); err != nil {
		return nil, err
	}
	if c.Kinds, err = s.Kinds(ctx); err != nil {
		return nil, err
	}
	c.Sortings, err = s.Sortings(ctx)
	return c, err
}

// Book returns the names in the chapters up to upto with what was decided
// about them. Later chapters have no part in it, not even in how a name of
// an earlier one is shown.
func (s *Store) Book(ctx context.Context, upto int) (*names.Book, error) {
	c, err := s.Read(ctx, upto)
	if err != nil {
		return nil, err
	}
	return c.Book(), nil
}

// Chapters returns the numbers of the chapters that have results.
func (s *Store) Chapters(ctx context.Context) ([]int, error) {
	var numbers []int
	err := s.query(ctx, "SELECT number FROM chapter ORDER BY number", nil, func(rows *sql.Rows) error {
		var n int
		err := rows.Scan(&n)
		numbers = append(numbers, n)
		return err
	})
	return numbers, err
}

// events returns the events of the chapters up to upto, in the order of the
// novel.
func (s *Store) events(ctx context.Context, upto int) ([]codex.Event, error) {
	var events []codex.Event
	at := map[int64]int{}
	err := s.query(ctx, `SELECT id, chapter, type, ifnull(subject, 0), subject_name, ifnull(object, 0), object_name, ifnull(owner, 0), owner_name,
		change, label, source, ifnull(speaker, 0), speaker_name, time, temporary, summary, evidence, problems, corrected
		FROM event WHERE chapter <= ? ORDER BY chapter, id`,
		[]any{upto}, func(rows *sql.Rows) error {
			var e codex.Event
			var problems string
			if err := rows.Scan(&e.ID, &e.Chapter, &e.Type, &e.SubjectID, &e.Subject, &e.ObjectID, &e.Object, &e.OwnerID, &e.Owner,
				&e.Change, &e.Label, &e.Source, &e.SpeakerID, &e.Speaker, &e.Time, &e.Temporary, &e.Summary, &e.Evidence, &problems, &e.Corrected); err != nil {
				return err
			}
			e.Problems = lines(problems)
			at[e.ID] = len(events)
			events = append(events, e)
			return nil
		})
	if err != nil {
		return nil, err
	}
	err = s.query(ctx, `SELECT event, attribute, value, kind FROM value
		WHERE event IN (SELECT id FROM event WHERE chapter <= ?) ORDER BY event, position`,
		[]any{upto}, func(rows *sql.Rows) error {
			var id int64
			var v novel.Value
			if err := rows.Scan(&id, &v.Attribute, &v.Value, &v.Kind); err != nil {
				return err
			}
			if i, ok := at[id]; ok {
				events[i].Values = append(events[i].Values, v)
			}
			return nil
		})
	return events, err
}

// listed returns everything the chapters up to upto list.
func (s *Store) listed(ctx context.Context, upto int) ([]codex.Listed, error) {
	var listed []codex.Listed
	at := map[int64]int{}
	err := s.query(ctx, "SELECT id, chapter, name, named, kind, description, problems, corrected, is_name, is_kind FROM mention WHERE chapter <= ? ORDER BY chapter, id",
		[]any{upto}, func(rows *sql.Rows) error {
			var l codex.Listed
			var problems string
			if err := rows.Scan(&l.ID, &l.Chapter, &l.Name, &l.Named, &l.Kind, &l.Description, &problems, &l.Corrected, &l.Is, &l.IsKind); err != nil {
				return err
			}
			l.Problems = lines(problems)
			at[l.ID] = len(listed)
			listed = append(listed, l)
			return nil
		})
	if err != nil {
		return nil, err
	}
	err = s.query(ctx, `SELECT mention, name FROM alias
		WHERE mention IN (SELECT id FROM mention WHERE chapter <= ?) ORDER BY mention, rowid`,
		[]any{upto}, func(rows *sql.Rows) error {
			var id int64
			var name string
			if err := rows.Scan(&id, &name); err != nil {
				return err
			}
			if i, ok := at[id]; ok {
				listed[i].Aliases = append(listed[i].Aliases, name)
			}
			return nil
		})
	return listed, err
}

func lines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}
