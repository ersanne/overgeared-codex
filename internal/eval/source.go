package eval

import (
	"path/filepath"

	"overgeared-codex/internal/corpus"
	"overgeared-codex/internal/jsonfile"
	"overgeared-codex/internal/novel"
	"overgeared-codex/internal/textmatch"
)

// Source is the directory in which an extraction run stored its results.
type Source struct {
	Name string
	Dir  string
}

// Sources names each directory after its last element, or after its whole
// path when two of them end alike.
func Sources(dirs []string) []Source {
	count := map[string]int{}
	for _, dir := range dirs {
		count[filepath.Base(filepath.Clean(dir))]++
	}
	sources := make([]Source, len(dirs))
	for i, dir := range dirs {
		name := filepath.Base(filepath.Clean(dir))
		if count[name] > 1 {
			name = filepath.Clean(dir)
		}
		sources[i] = Source{Name: name, Dir: dir}
	}
	return sources
}

// Run reads what the run claims about a chapter, along with its stored
// result. The error is fs.ErrNotExist when the run has no result for the
// chapter.
func (s Source) Run(chapter int, text textmatch.Text) (Run, novel.Extraction, error) {
	var x novel.Extraction
	if err := jsonfile.Read(corpus.Path(s.Dir, chapter), &x); err != nil {
		return Run{}, x, err
	}
	claims, unscored := Claims(x, text)
	return Run{Name: s.Name, Claims: claims, Unscored: unscored}, x, nil
}
