// Package corpus stores the imported chapters of a novel, one JSON file each.
package corpus

import (
	"fmt"
	"path/filepath"

	"overgeared-codex/internal/jsonfile"
)

// Chapter is one chapter as imported from an EPUB.
type Chapter struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	// Source names the EPUB file and the document inside it.
	Source string `json:"source"`
	// Text holds the paragraphs, separated by blank lines.
	Text string `json:"text"`
}

// Path returns the file of chapter n inside dir.
func Path(dir string, n int) string {
	return filepath.Join(dir, fmt.Sprintf("%04d.json", n))
}

// Save writes c into dir.
func Save(dir string, c Chapter) error {
	return jsonfile.Write(Path(dir, c.Number), c)
}

// Load reads chapter n from dir.
func Load(dir string, n int) (Chapter, error) {
	var c Chapter
	err := jsonfile.Read(Path(dir, n), &c)
	return c, err
}
