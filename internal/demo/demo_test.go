package demo

import (
	"context"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"

	"overgeared-codex/internal/store"
)

func TestSameEveryTime(t *testing.T) {
	a, b := Novel(450), Novel(450)
	if !reflect.DeepEqual(a, b) {
		t.Error("two calls differ")
	}
	if !reflect.DeepEqual(Novel(100), a[:len(Novel(100))]) {
		t.Error("a shorter novel is not the start of a longer one")
	}
}

func TestChapters(t *testing.T) {
	if got, want := len(Novel(450)), 450-len(missing); got != want {
		t.Errorf("got %d chapters, want %d", got, want)
	}
}

func TestLeadLevels(t *testing.T) {
	count, last := 0, 0
	for _, x := range Novel(450) {
		for _, e := range x.Events {
			if e.Subject != lead || e.Source == "speech" || e.Time != "now" || e.Temporary != "" || len(e.Problems) > 0 {
				continue
			}
			for _, v := range e.Values {
				level, err := strconv.Atoi(v.Value)
				// A vague value such as "over 150" is no number.
				if v.Attribute != "level" || v.Kind != "absolute" || err != nil {
					continue
				}
				if level < last {
					t.Errorf("chapter %d: level %d after %d", x.Chapter, level, last)
				}
				count, last = count+1, level
			}
		}
		if x.Chapter == 412 && (last < 180 || last > 200) {
			t.Errorf("level %d by chapter 412, want about 190", last)
		}
	}
	if count < 40 {
		t.Errorf("got %d levels, want at least 40", count)
	}
}

// Every name an event holds is one that its chapter lists, as the checks
// require of a result without problems.
func TestEventsNameListedEntities(t *testing.T) {
	for _, x := range Novel(450) {
		listed := map[string]bool{"": true}
		for _, e := range x.Entities {
			listed[e.Name] = true
		}
		for _, e := range x.Events {
			if !listed[e.Subject] || !listed[e.Object] || !listed[e.Owner] || !listed[e.Speaker] {
				t.Errorf("chapter %d names an entity it does not list: %q, %q, %q", x.Chapter, e.Subject, e.Object, e.Owner)
			}
		}
	}
}

func TestBuild(t *testing.T) {
	ctx := context.Background()
	s, err := store.Create(ctx, filepath.Join(t.TempDir(), "demo.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	novel := Novel(450)
	if err := s.Build(ctx, store.Origin{}, novel); err != nil {
		t.Fatal(err)
	}
	if err := s.Decide(ctx, Decisions()...); err != nil {
		t.Fatal(err)
	}
	chapters, err := s.Chapters(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(chapters) != len(novel) {
		t.Errorf("the database has %d chapters, want %d", len(chapters), len(novel))
	}
}
