package epub

import (
	"archive/zip"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

const containerXML = `<?xml version="1.0"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles>
</container>`

const packageOPF = `<?xml version="1.0"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0">
  <manifest>
    <item id="cover" href="cover.xhtml" media-type="application/xhtml+xml"/>
    <item id="c1" href="text/ch%201.xhtml" media-type="application/xhtml+xml"/>
    <item id="c23" href="text/ch2-3.xhtml" media-type="application/xhtml+xml"/>
    <item id="c4" href="text/ch4.xhtml" media-type="application/xhtml+xml"/>
    <item id="c5" href="text/ch5.xhtml" media-type="application/xhtml+xml"/>
    <item id="css" href="style.css" media-type="text/css"/>
  </manifest>
  <spine>
    <itemref idref="cover"/><itemref idref="c1"/><itemref idref="c23"/><itemref idref="c4"/><itemref idref="c5"/>
  </spine>
</package>`

func page(title, body string) string {
	return `<?xml version="1.0" encoding="utf-8"?>
<html xmlns="http://www.w3.org/1999/xhtml"><head><title>` + title + `</title>
<style>p { margin: 0 }</style></head><body>` + body + `</body></html>`
}

func writeEPUB(t *testing.T, files map[string]string) string {
	t.Helper()
	name := filepath.Join(t.TempDir(), "book.epub")
	f, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for path, content := range files {
		w, err := zw.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return name
}

func TestRead(t *testing.T) {
	file := writeEPUB(t, map[string]string{
		"META-INF/container.xml": containerXML,
		"OEBPS/content.opf":      packageOPF,
		"OEBPS/style.css":        "p { margin: 0 }",
		"OEBPS/cover.xhtml":      page("Book", `<h1>The Book</h1><p>Chapter 9 is the best one, a reviewer wrote.</p>`),
		// A heading element, HTML entities, a status window with line breaks.
		"OEBPS/text/ch 1.xhtml": page("Book", `
			<h1>Chapter 1: The  Forge</h1>
			<p>Maren lifted the hammer.&nbsp;It was <em>heavy</em>.</p>
			<blockquote>[Your level has risen.]<br/>[Strength +2]</blockquote>
			<p>&ldquo;Again,&rdquo; she said.</p>`),
		// Two chapters in one document, text before the first heading.
		"OEBPS/text/ch2-3.xhtml": page("Book", `
			<p>Volume One</p>
			<h2>Chapter 2</h2><p>Second.</p>
			<h2>Chapter 3</h2><p>Third.</p><p>More.</p>`),
		// The chapter is named only in the document title.
		"OEBPS/text/ch4.xhtml": page("Chapter 4", `<p>Fourth.</p>`),
		// A heading with nothing under it.
		"OEBPS/text/ch5.xhtml": page("Book", `<h1>Chapter 5</h1>`),
	})

	res, err := Read(file)
	if err != nil {
		t.Fatal(err)
	}

	type chapter struct {
		Number              int
		Title, Source, Text string
	}
	var got []chapter
	for _, c := range res.Chapters {
		got = append(got, chapter{c.Number, c.Title, c.Source, c.Text})
	}
	want := []chapter{
		{1, "Chapter 1: The Forge", "book.epub#OEBPS/text/ch 1.xhtml",
			"Maren lifted the hammer. It was heavy.\n\n[Your level has risen.]\n\n[Strength +2]\n\n\u201cAgain,\u201d she said."},
		{2, "Chapter 2", "book.epub#OEBPS/text/ch2-3.xhtml", "Second."},
		{3, "Chapter 3", "book.epub#OEBPS/text/ch2-3.xhtml", "Third.\n\nMore."},
		{4, "Chapter 4", "book.epub#OEBPS/text/ch4.xhtml", "Fourth."},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("chapters:\n got %#v\nwant %#v", got, want)
	}

	if len(res.Skipped) != 1 || res.Skipped[0].Path != "OEBPS/cover.xhtml" || res.Skipped[0].Chars == 0 {
		t.Errorf("skipped: got %+v, want the cover", res.Skipped)
	}
	if !reflect.DeepEqual(res.Empty, []int{5}) {
		t.Errorf("empty: got %v, want [5]", res.Empty)
	}
}

func TestReadRejectsOtherFiles(t *testing.T) {
	file := filepath.Join(t.TempDir(), "notes.epub")
	if err := os.WriteFile(file, []byte("not a zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(file); err == nil {
		t.Error("want an error for a file that is not an EPUB")
	}
}
