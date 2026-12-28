package corrections

import (
	"cmp"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"

	"overgeared-codex/internal/jsonfile"
	"overgeared-codex/internal/names"
)

// Names is what a model and people decided about the names.
type Names struct {
	Decisions []names.Decision `json:"decisions"`
	// Narrators are who tells the chapters that do not name their narrator.
	Narrators map[int]names.Name `json:"narrators,omitempty"`
	// Kinds are the kinds of entities that the chapters file differently.
	Kinds []names.Filing `json:"kinds,omitempty"`
	// Sortings are the sorts, races and factions of the names.
	Sortings []names.Sorting `json:"sortings,omitempty"`
}

func (d Dir) namesFile() string { return filepath.Join(string(d), "names.json") }

// LoadNames returns what was decided about the names, and false if there is no
// file yet.
func (d Dir) LoadNames() (Names, bool, error) {
	n := Names{Narrators: map[int]names.Name{}}
	err := jsonfile.Read(d.namesFile(), &n)
	if errors.Is(err, fs.ErrNotExist) {
		return n, false, nil
	}
	return n, err == nil, err
}

// SaveNames stores the decisions in the order of the names, so that a change
// to one is a small difference in the file.
func (d Dir) SaveNames(n Names) error {
	slices.SortFunc(n.Decisions, func(x, y names.Decision) int {
		return cmp.Or(cmp.Compare(x.A.Key, y.A.Key), cmp.Compare(x.A.Family, y.A.Family), cmp.Compare(x.B.Key, y.B.Key), cmp.Compare(x.B.Family, y.B.Family))
	})
	slices.SortFunc(n.Kinds, func(x, y names.Filing) int {
		return cmp.Or(cmp.Compare(x.Key, y.Key), cmp.Compare(x.Family, y.Family))
	})
	slices.SortStableFunc(n.Sortings, names.Sorting.Compare)
	return jsonfile.Write(d.namesFile(), n)
}

// Decide adds decisions. One by the model never replaces one by a person.
func (n *Names) Decide(decisions ...names.Decision) {
	for _, d := range decisions {
		i := slices.IndexFunc(n.Decisions, func(old names.Decision) bool { return old.Pair == d.Pair })
		switch {
		case i < 0:
			n.Decisions = append(n.Decisions, d)
		case n.Decisions[i].By != names.ByPerson || d.By == names.ByPerson:
			n.Decisions[i] = d
		}
	}
}

// Forget takes a decision back.
func (n *Names) Forget(pair names.Pair) {
	n.Decisions = slices.DeleteFunc(n.Decisions, func(d names.Decision) bool { return d.Pair == pair })
}

// SetNarrator says who tells the chapters. The zero Name takes back what was
// said.
func (n *Names) SetNarrator(id names.Name, chapters []int) {
	for _, chapter := range chapters {
		if id == (names.Name{}) {
			delete(n.Narrators, chapter)
		} else {
			n.Narrators[chapter] = id
		}
	}
}

// SetKind says what kind of thing a name stands for. An empty kind takes back
// what was said.
func (n *Names) SetKind(f names.Filing) {
	n.Kinds = slices.DeleteFunc(n.Kinds, func(old names.Filing) bool { return old.Name == f.Name })
	if f.Kind != "" {
		n.Kinds = append(n.Kinds, f)
	}
}
