package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"overgeared-codex/internal/names"
	"overgeared-codex/internal/novel"
)

func result(chapter int) novel.Extraction {
	entity := func(name, kind string, problems []string, aliases ...string) novel.CheckedEntity {
		return novel.CheckedEntity{Entity: novel.Entity{Name: name, Named: true, Kind: kind, Aliases: aliases}, Problems: problems}
	}
	event := func(kind, subject, object, evidence string, problems ...string) novel.CheckedEvent {
		return novel.CheckedEvent{Problems: problems, Event: novel.Event{Type: kind, Subject: subject, Object: object, Evidence: evidence,
			Values: []novel.Value{{Attribute: "level", Value: "4", Kind: "absolute"}, {Attribute: "level", Value: "5", Kind: "absolute"}}}}
	}
	borrowed := event("class", "Maren", "Frost Sage", "Maren was a Frost Sage.")
	borrowed.Temporary = "Spirit Union"
	return novel.Extraction{
		Chapter: chapter,
		Entities: []novel.CheckedEntity{
			entity("Maren’s Hammer", "item", nil),
			entity("Maren", "character", []string{novel.AliasProblem("Mara")}, "Mare", "Mara"),
			entity("Invented", "character", []string{novel.NameProblem}),
			entity("Frost Sage", "class", nil),
		},
		Events: []novel.CheckedEvent{
			// An event can spell a name with other quotes than the list.
			event("item", "Maren", "Maren's Hammer", "Maren lifted the hammer."),
			event("stat", "Maren", "", "Not in the chapter.", "evidence not in chapter"),
			borrowed,
		},
	}
}

func TestBuildAndMentions(t *testing.T) {
	ctx := context.Background()
	s, err := Create(ctx, filepath.Join(t.TempDir(), "sub", "codex.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	// The second build replaces the first.
	for _, chapters := range [][]int{{1, 2, 3}, {1}} {
		var results []novel.Extraction
		for _, n := range chapters {
			results = append(results, result(n))
		}
		if err := s.Build(ctx, Origin{}, results); err != nil {
			t.Fatal(err)
		}
	}
	c, err := s.Read(ctx, AllChapters)
	if err != nil {
		t.Fatal(err)
	}
	got := c.Mentions()
	lifted, sage := "Maren lifted the hammer.", "Maren was a Frost Sage."
	want := []names.Mention{
		{ID: 10001, Chapter: 1, Name: "Maren’s Hammer", Named: true, Kind: "item", Quotes: []string{lifted}},
		// The class is hers only for a while, so it does not count as hers.
		{ID: 10002, Chapter: 1, Name: "Maren", Named: true, Kind: "character", Aliases: []string{"Mare"}, Quotes: []string{lifted, sage}, Has: []names.Name{names.Of("Maren's Hammer", "item")}},
		{ID: 10004, Chapter: 1, Name: "Frost Sage", Named: true, Kind: "class", Quotes: []string{sage}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("mentions:\n got %+v\nwant %+v", got, want)
	}
}

func TestDecisionsSurviveABuild(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "codex.db")
	s, err := Create(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	pair := names.NewPair(names.Of("Maren", "character"), names.Of("Mare", "character"))
	decide := func(verdict names.Verdict, by string) {
		t.Helper()
		if err := s.Decide(ctx, names.Decision{Pair: pair, Verdict: verdict, By: by, From: 3, Reason: "why", Seen: 9}); err != nil {
			t.Fatal(err)
		}
	}
	decide(names.Unsure, names.ByModel)
	decide(names.Same, names.ByPerson)
	// A model does not overrule a person.
	decide(names.Different, names.ByModel)
	sorted := []names.Sorting{{Name: names.Of("Maren", "character"), Field: names.AsRace, Value: "selkie", Label: "half", From: 2, By: names.ByPerson}}
	if err := s.SetSortings(ctx, sorted); err != nil {
		t.Fatal(err)
	}
	if err := s.Build(ctx, Origin{}, []novel.Extraction{result(1)}); err != nil {
		t.Fatal(err)
	}
	s.Close()

	s, err = Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got, err := s.Decisions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []names.Decision{{Pair: pair, Verdict: names.Same, By: names.ByPerson, From: 3, Reason: "why", Seen: 9}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("decisions:\n got %+v\nwant %+v", got, want)
	}
	if got, err := s.Sortings(ctx); err != nil || !reflect.DeepEqual(got, sorted) {
		t.Errorf("sortings: got %+v, %v; want %+v", got, err, sorted)
	}
	decide(names.Different, names.ByPerson)
	if got, _ := s.Decisions(ctx); got[0].Verdict != names.Different {
		t.Error("a person cannot change their mind")
	}
}

func TestOpenDoesNotCreate(t *testing.T) {
	if _, err := Open(context.Background(), filepath.Join(t.TempDir(), "codex.db")); err == nil {
		t.Error("got no error for a database that does not exist")
	}
}

func TestNarrators(t *testing.T) {
	ctx := context.Background()
	s, err := Create(ctx, filepath.Join(t.TempDir(), "codex.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	maren, tobben := names.Of("Maren", "character"), names.Of("Old Tobben", "character")
	for _, set := range []struct {
		id       names.Name
		chapters []int
	}{{maren, []int{1, 2, 3}}, {tobben, []int{2}}, {names.Name{}, []int{3, 4}}} {
		if err := s.SetNarrator(ctx, set.id, set.chapters); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Build(ctx, Origin{}, []novel.Extraction{result(1)}); err != nil {
		t.Fatal(err)
	}
	got, err := s.Narrators(ctx)
	if want := map[int]names.Name{1: maren, 2: tobben}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, %v; want %v", got, err, want)
	}
}

func TestUpgradeFromVersion1(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	old := filepath.Join(dir, "old.db")
	script, err := os.ReadFile("testdata/version1.sql")
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", old)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(string(script) + `
		INSERT INTO chapter VALUES (1, 'm', 'p'), (2, 'm', 'p'), (3, 'm', 'p');
		INSERT INTO mention (chapter, name, named, kind, description, problems) VALUES
			(1, 'the narrator', 0, 'character', '', ''), (2, 'Maren', 1, 'character', '', ''), (3, 'The narrator', 0, 'character', '', '');
		INSERT INTO event (chapter, type, subject_name, object_name, source, time, summary, evidence, problems)
			VALUES (2, 'stat', 'Maren', '', 'system', 'now', '', '', '');
		INSERT INTO decision VALUES
			('maren', 'being', 'narrator', 'being', 'same', 0, '', 0, 'person', ''),
			('mare', 'being', 'maren', 'being', 'same', 0, 'why', 2, 'model', 'm');
		PRAGMA user_version = 1;`)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()

	// The second time, the database is of the current version already.
	for range 2 {
		s, err := Open(ctx, old)
		if err != nil {
			t.Fatal(err)
		}
		maren := names.Of("Maren", "character")
		narrators, err := s.Narrators(ctx)
		if want := map[int]names.Name{1: maren, 3: maren}; err != nil || !reflect.DeepEqual(narrators, want) {
			t.Errorf("narrators: got %v, %v; want %v", narrators, err, want)
		}
		decisions, err := s.Decisions(ctx)
		if err != nil || len(decisions) != 1 || decisions[0].Reason != "why" {
			t.Errorf("decisions: got %v, %v; want the one about names", decisions, err)
		}
		s.Close()
	}

	fresh, err := Create(ctx, filepath.Join(dir, "new.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	upgraded, err := Open(ctx, old)
	if err != nil {
		t.Fatal(err)
	}
	defer upgraded.Close()
	if got, want := columns(t, upgraded), columns(t, fresh); !reflect.DeepEqual(got, want) {
		t.Errorf("columns after the upgrade:\n got %v\nwant %v", got, want)
	}
}

func columns(t *testing.T, s *Store) []string {
	t.Helper()
	var all []string
	err := s.query(context.Background(), `SELECT t.name || '.' || c.name || ' ' || c.type || ' ' || c."notnull" || ' ' || ifnull(c.dflt_value, '')
		FROM sqlite_master t, pragma_table_info(t.name) c WHERE t.type = 'table' ORDER BY t.name, c.cid`, nil, func(rows *sql.Rows) error {
		var column string
		err := rows.Scan(&column)
		all = append(all, column)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return all
}

func TestSkillsKeepTheirOwner(t *testing.T) {
	ctx := context.Background()
	s, err := Create(ctx, filepath.Join(t.TempDir(), "codex.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	x := result(1)
	for _, owner := range []string{"Maren", ""} {
		x.Events = append(x.Events, novel.CheckedEvent{Event: novel.Event{Type: "stat", Subject: "Ember Strike", Owner: owner}})
	}
	if err := s.Build(ctx, Origin{}, []novel.Extraction{x}); err != nil {
		t.Fatal(err)
	}
	var got []string
	err = s.query(ctx, `SELECT e.owner_name || '/' || ifnull(m.name, 'nobody') FROM event e LEFT JOIN mention m ON m.id = e.owner
		WHERE e.subject_name = 'Ember Strike' ORDER BY e.id`, nil, func(rows *sql.Rows) error {
		var owner string
		err := rows.Scan(&owner)
		got = append(got, owner)
		return err
	})
	if want := []string{"Maren/Maren", "/nobody"}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("owners: got %q, %v; want %q", got, err, want)
	}
}

func TestOpenRefusesANewerDatabase(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "codex.db")
	s, err := Create(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(fmt.Sprintf("PRAGMA user_version = %d", version+1)); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if s, err := Open(ctx, path); err == nil {
		s.Close()
		t.Error("got no error for a database of a newer version")
	}
}
