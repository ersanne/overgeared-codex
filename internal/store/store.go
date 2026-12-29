// Package store keeps the results of all chapters, and what was decided
// about their names, in one SQLite file.
package store

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite" // the "sqlite" driver

	"overgeared-codex/internal/codex"
	"overgeared-codex/internal/names"
	"overgeared-codex/internal/novel"
)

//go:embed schema.sql
var schema string

//go:embed upgrade1.sql
var upgrade1 string

//go:embed upgrade2.sql
var upgrade2 string

//go:embed upgrade3.sql
var upgrade3 string

//go:embed upgrade4.sql
var upgrade4 string

//go:embed upgrade5.sql
var upgrade5 string

//go:embed upgrade6.sql
var upgrade6 string

// upgrades holds what turns a database of each version into the next.
var upgrades = map[int]string{1: upgrade1, 2: upgrade2, 3: upgrade3, 4: upgrade4, 5: upgrade5, 6: upgrade6}

// version changes with the schema.
const version = 7

// Store is an open database.
type Store struct{ db *sql.DB }

// Create opens the database at path and creates it if it does not exist.
func Create(ctx context.Context, path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	return open(ctx, path)
}

// Open opens the database at path, which must exist.
func Open(ctx context.Context, path string) (*Store, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	return open(ctx, path)
}

func open(ctx context.Context, path string) (*Store, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	s := &Store{db}
	if err := s.prepare(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return s, nil
}

func (s *Store) prepare(ctx context.Context) error {
	return s.change(ctx, func(tx *sql.Tx) error {
		var have int
		if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&have); err != nil {
			return err
		}
		if have == version {
			return nil
		}
		if have > version {
			return fmt.Errorf("the database has schema version %d, this program knows version %d", have, version)
		}
		scripts := []string{schema}
		if have > 0 {
			scripts = nil
			for v := have; v < version; v++ {
				scripts = append(scripts, upgrades[v])
			}
		}
		for _, script := range scripts {
			if _, err := tx.ExecContext(ctx, script); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", version))
		return err
	})
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// change runs f in a transaction.
func (s *Store) change(ctx context.Context, f func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := f(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// Origin says where the chapters of a database come from.
type Origin struct {
	// Results and Corrections are the directories of the results and of what
	// people corrected in them.
	Results, Corrections string
}

// Build replaces what the chapters say with the given results, which come from
// origin and are corrected. Decisions about names and narrators stay.
func (s *Store) Build(ctx context.Context, origin Origin, results []novel.Extraction) error {
	return s.change(ctx, func(tx *sql.Tx) error {
		for _, table := range []string{"value", "event", "alias", "mention", "chapter", "origin"} {
			if _, err := tx.ExecContext(ctx, "DELETE FROM "+table); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO origin VALUES (?, ?)", origin.Results, origin.Corrections); err != nil {
			return err
		}
		for _, x := range results {
			if err := insert(ctx, tx, x); err != nil {
				return fmt.Errorf("chapter %d: %w", x.Chapter, err)
			}
		}
		return nil
	})
}

// Replace puts another result in the place of that of the same chapter.
func (s *Store) Replace(ctx context.Context, x novel.Extraction) error {
	return s.change(ctx, func(tx *sql.Tx) error {
		for _, query := range []string{
			"DELETE FROM value WHERE event IN (SELECT id FROM event WHERE chapter = ?)",
			"DELETE FROM event WHERE chapter = ?",
			"DELETE FROM alias WHERE mention IN (SELECT id FROM mention WHERE chapter = ?)",
			"DELETE FROM mention WHERE chapter = ?",
			"DELETE FROM chapter WHERE number = ?",
		} {
			if _, err := tx.ExecContext(ctx, query, x.Chapter); err != nil {
				return err
			}
		}
		return insert(ctx, tx, x)
	})
}

// Origin returns where the chapters come from. Both directories are empty if
// they come from nowhere, or if an older version built the database.
func (s *Store) Origin(ctx context.Context) (Origin, error) {
	var origin Origin
	err := s.db.QueryRowContext(ctx, "SELECT results, corrections FROM origin").Scan(&origin.Results, &origin.Corrections)
	if errors.Is(err, sql.ErrNoRows) {
		return Origin{}, nil
	}
	return origin, err
}

func insert(ctx context.Context, tx *sql.Tx, x novel.Extraction) error {
	if _, err := tx.ExecContext(ctx, "INSERT INTO chapter VALUES (?, ?, ?)", x.Chapter, x.Model, x.Prompt); err != nil {
		return err
	}
	ref := func(id int64) sql.NullInt64 { return sql.NullInt64{Int64: id, Valid: id != 0} }
	listed, events := codex.Number(x)
	for _, l := range listed {
		_, err := tx.ExecContext(ctx, `INSERT INTO mention (id, chapter, name, named, kind, description, problems, corrected, is_name, is_kind)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			l.ID, l.Chapter, l.Name, l.Named, l.Kind, l.Description, strings.Join(l.Problems, "\n"), l.Corrected, l.Is, l.IsKind)
		if err != nil {
			return err
		}
		for _, alias := range l.Aliases {
			if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO alias VALUES (?, ?)", l.ID, alias); err != nil {
				return err
			}
		}
	}
	for _, e := range events {
		_, err := tx.ExecContext(ctx, `INSERT INTO event (id, chapter, type, subject, subject_name, object, object_name, source, time, summary, evidence,
			problems, temporary, owner, owner_name, change, label, speaker, speaker_name, corrected)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			e.ID, e.Chapter, e.Type, ref(e.SubjectID), e.Subject, ref(e.ObjectID), e.Object, e.Source, e.Time, e.Summary, e.Evidence,
			strings.Join(e.Problems, "\n"), e.Temporary, ref(e.OwnerID), e.Owner, e.Change, e.Label, ref(e.SpeakerID), e.Speaker, e.Corrected)
		if err != nil {
			return err
		}
		for i, v := range e.Values {
			if _, err := tx.ExecContext(ctx, "INSERT INTO value VALUES (?, ?, ?, ?, ?)", e.ID, i, v.Attribute, v.Value, v.Kind); err != nil {
				return err
			}
		}
	}
	return nil
}

// AllChapters sets no limit where a method takes the last chapter to read.
const AllChapters = math.MaxInt

// Decisions returns what was decided about names.
func (s *Store) Decisions(ctx context.Context) ([]names.Decision, error) {
	var decisions []names.Decision
	err := s.query(ctx, "SELECT a, a_family, b, b_family, verdict, from_chapter, reason, seen, decided_by, model FROM decision ORDER BY a, a_family, b, b_family",
		nil, func(rows *sql.Rows) error {
			var d names.Decision
			if err := rows.Scan(&d.A.Key, &d.A.Family, &d.B.Key, &d.B.Family, &d.Verdict, &d.From, &d.Reason, &d.Seen, &d.By, &d.Model); err != nil {
				return err
			}
			decisions = append(decisions, d)
			return nil
		})
	return decisions, err
}

// Decide stores decisions. One by the model never replaces one by a person.
func (s *Store) Decide(ctx context.Context, decisions ...names.Decision) error {
	return s.change(ctx, func(tx *sql.Tx) error {
		for _, d := range decisions {
			_, err := tx.ExecContext(ctx, `INSERT INTO decision VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT DO UPDATE SET verdict = excluded.verdict, from_chapter = excluded.from_chapter, reason = excluded.reason,
					seen = excluded.seen, decided_by = excluded.decided_by, model = excluded.model
				WHERE decision.decided_by <> ? OR excluded.decided_by = ?`,
				d.A.Key, d.A.Family, d.B.Key, d.B.Family, d.Verdict, d.From, d.Reason, d.Seen, d.By, d.Model, names.ByPerson, names.ByPerson)
			if err != nil {
				return err
			}
		}
		return nil
	})
}

// Forget takes a decision back.
func (s *Store) Forget(ctx context.Context, pair names.Pair) error {
	return s.change(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "DELETE FROM decision WHERE a = ? AND a_family = ? AND b = ? AND b_family = ?",
			pair.A.Key, pair.A.Family, pair.B.Key, pair.B.Family)
		return err
	})
}

// SetNames replaces all decisions, narrators, kinds and sortings.
func (s *Store) SetNames(ctx context.Context, decisions []names.Decision, narrators map[int]names.Name, kinds []names.Filing, sortings []names.Sorting) error {
	err := s.change(ctx, func(tx *sql.Tx) error {
		for _, table := range []string{"decision", "narrator", "kind"} {
			if _, err := tx.ExecContext(ctx, "DELETE FROM "+table); err != nil {
				return err
			}
		}
		for n, id := range narrators {
			if _, err := tx.ExecContext(ctx, "INSERT INTO narrator VALUES (?, ?, ?)", n, id.Key, id.Family); err != nil {
				return err
			}
		}
		for _, f := range kinds {
			if _, err := tx.ExecContext(ctx, "INSERT INTO kind VALUES (?, ?, ?)", f.Key, f.Family, f.Kind); err != nil {
				return err
			}
		}
		return setSortings(ctx, tx, sortings)
	})
	if err != nil {
		return err
	}
	return s.Decide(ctx, decisions...)
}

// Kinds returns the kinds that somebody decided for names.
func (s *Store) Kinds(ctx context.Context) ([]names.Filing, error) {
	var kinds []names.Filing
	err := s.query(ctx, "SELECT name, family, kind FROM kind ORDER BY name, family", nil, func(rows *sql.Rows) error {
		var f names.Filing
		err := rows.Scan(&f.Key, &f.Family, &f.Kind)
		kinds = append(kinds, f)
		return err
	})
	return kinds, err
}

// SetKind stores what kind of thing a name stands for. An empty kind takes back
// what was stored.
func (s *Store) SetKind(ctx context.Context, f names.Filing) error {
	return s.change(ctx, func(tx *sql.Tx) error {
		query, args := "INSERT OR REPLACE INTO kind VALUES (?, ?, ?)", []any{f.Key, f.Family, f.Kind}
		if f.Kind == "" {
			query, args = "DELETE FROM kind WHERE name = ? AND family = ?", args[:2]
		}
		_, err := tx.ExecContext(ctx, query, args...)
		return err
	})
}

// Sortings returns the sorts, races and factions that were decided.
func (s *Store) Sortings(ctx context.Context) ([]names.Sorting, error) {
	var sortings []names.Sorting
	err := s.query(ctx, "SELECT name, family, field, value, label, from_chapter, decided_by, value_family FROM sorting ORDER BY name, family, field, from_chapter, value", nil, func(rows *sql.Rows) error {
		var o names.Sorting
		err := rows.Scan(&o.Key, &o.Family, &o.Field, &o.Value, &o.Label, &o.From, &o.By, &o.ValueFamily)
		sortings = append(sortings, o)
		return err
	})
	return sortings, err
}

// SetSortings replaces all sorts, races and factions.
func (s *Store) SetSortings(ctx context.Context, sortings []names.Sorting) error {
	return s.change(ctx, func(tx *sql.Tx) error { return setSortings(ctx, tx, sortings) })
}

func setSortings(ctx context.Context, tx *sql.Tx, sortings []names.Sorting) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM sorting"); err != nil {
		return err
	}
	for _, o := range sortings {
		_, err := tx.ExecContext(ctx, "INSERT OR REPLACE INTO sorting VALUES (?, ?, ?, ?, ?, ?, ?, ?)", o.Key, o.Family, o.Field, o.Value, o.Label, o.From, o.By, o.ValueFamily)
		if err != nil {
			return err
		}
	}
	return nil
}

// Narrators returns who tells the chapters that do not name their narrator.
func (s *Store) Narrators(ctx context.Context) (map[int]names.Name, error) {
	narrators := map[int]names.Name{}
	err := s.query(ctx, "SELECT chapter, name, family FROM narrator", nil, func(rows *sql.Rows) error {
		var chapter int
		var id names.Name
		if err := rows.Scan(&chapter, &id.Key, &id.Family); err != nil {
			return err
		}
		narrators[chapter] = id
		return nil
	})
	return narrators, err
}

// SetNarrator stores who tells the chapters. The zero Name takes back what
// was stored.
func (s *Store) SetNarrator(ctx context.Context, id names.Name, chapters []int) error {
	return s.change(ctx, func(tx *sql.Tx) error {
		for _, n := range chapters {
			query, args := "INSERT OR REPLACE INTO narrator VALUES (?, ?, ?)", []any{n, id.Key, id.Family}
			if id == (names.Name{}) {
				query, args = "DELETE FROM narrator WHERE chapter = ?", args[:1]
			}
			if _, err := tx.ExecContext(ctx, query, args...); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) query(ctx context.Context, query string, args []any, each func(rows *sql.Rows) error) error {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := each(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}
