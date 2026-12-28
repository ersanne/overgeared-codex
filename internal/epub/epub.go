// Package epub reads the chapters of a novel out of an EPUB file.
package epub

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"io"
	"net/url"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"overgeared-codex/internal/corpus"
)

// Result is what one EPUB file holds.
type Result struct {
	Chapters []corpus.Chapter
	// Skipped lists the documents without a chapter heading, such as the
	// cover or the table of contents.
	Skipped []Document
	// Empty lists the chapter numbers whose heading had no text under it.
	Empty []int
}

// Document is a file inside the EPUB that the reader left out.
type Document struct {
	Path  string
	Chars int
}

// A chapter runs from its heading to the next heading or to the end of its
// document. A heading is a short line that starts with "Chapter <number>".
var chapterHeading = regexp.MustCompile(`(?i)^chapter\s+(\d+)\b`)

const maxHeadingLen = 100

// Read returns the chapters of the EPUB at file in reading order.
func Read(file string) (Result, error) {
	zr, err := zip.OpenReader(file)
	if err != nil {
		return Result{}, fmt.Errorf("open %s: %w", file, err)
	}
	defer zr.Close()

	files := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		files[f.Name] = f
	}

	docs, err := spine(files)
	if err != nil {
		return Result{}, fmt.Errorf("%s: %w", file, err)
	}

	var res Result
	for _, name := range docs {
		title, blocks, err := readDocument(files[name])
		if err != nil {
			return Result{}, fmt.Errorf("%s: %s: %w", file, name, err)
		}
		chapters := split(title, blocks)
		if len(chapters) == 0 {
			res.Skipped = append(res.Skipped, Document{Path: name, Chars: chars(blocks)})
			continue
		}
		for _, c := range chapters {
			if c.Text == "" {
				res.Empty = append(res.Empty, c.Number)
				continue
			}
			c.Source = filepath.Base(file) + "#" + name
			res.Chapters = append(res.Chapters, c)
		}
	}
	return res, nil
}

// spine returns the paths of the content documents in reading order.
func spine(files map[string]*zip.File) ([]string, error) {
	var container struct {
		Rootfiles []struct {
			FullPath string `xml:"full-path,attr"`
		} `xml:"rootfiles>rootfile"`
	}
	if err := decodeXML(files["META-INF/container.xml"], &container); err != nil {
		return nil, fmt.Errorf("container.xml: %w", err)
	}
	if len(container.Rootfiles) == 0 {
		return nil, fmt.Errorf("container.xml names no package file")
	}
	opfPath := container.Rootfiles[0].FullPath

	var pkg struct {
		Items []struct {
			ID   string `xml:"id,attr"`
			Href string `xml:"href,attr"`
		} `xml:"manifest>item"`
		Refs []struct {
			IDRef string `xml:"idref,attr"`
		} `xml:"spine>itemref"`
	}
	if err := decodeXML(files[opfPath], &pkg); err != nil {
		return nil, fmt.Errorf("%s: %w", opfPath, err)
	}

	hrefs := make(map[string]string, len(pkg.Items))
	for _, it := range pkg.Items {
		hrefs[it.ID] = it.Href
	}
	var docs []string
	for _, ref := range pkg.Refs {
		href, ok := hrefs[ref.IDRef]
		if !ok {
			continue
		}
		if unescaped, err := url.PathUnescape(href); err == nil {
			href = unescaped
		}
		name := path.Join(path.Dir(opfPath), href)
		if files[name] == nil {
			return nil, fmt.Errorf("%s lists %s, which is not in the archive", opfPath, name)
		}
		docs = append(docs, name)
	}
	return docs, nil
}

func decodeXML(f *zip.File, v any) error {
	if f == nil {
		return fmt.Errorf("file is missing")
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	return xml.NewDecoder(rc).Decode(v)
}

// block is one paragraph or heading of a document.
type block struct {
	text    string
	heading bool
}

// blockElements end the paragraph that is being collected. A line break
// counts, so that the lines of a status window stay separate.
var blockElements = map[string]bool{
	"p": true, "div": true, "br": true, "hr": true, "li": true, "ul": true, "ol": true,
	"blockquote": true, "pre": true, "section": true, "article": true, "body": true,
	"table": true, "tr": true, "td": true, "th": true, "dt": true, "dd": true,
	"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
}

func isHeading(name string) bool {
	return len(name) == 2 && name[0] == 'h' && name[1] >= '1' && name[1] <= '6'
}

// readDocument returns the title and the text blocks of an XHTML document.
func readDocument(f *zip.File) (title string, blocks []block, err error) {
	rc, err := f.Open()
	if err != nil {
		return "", nil, err
	}
	defer rc.Close()

	// Real-world EPUBs use HTML entities and are not always well-formed.
	d := xml.NewDecoder(rc)
	d.Strict = false
	d.AutoClose = xml.HTMLAutoClose
	d.Entity = xml.HTMLEntity

	var (
		buf      strings.Builder
		headings int
		inHead   bool
		inTitle  bool
	)
	flush := func() {
		if text := strings.Join(strings.Fields(buf.String()), " "); text != "" {
			blocks = append(blocks, block{text: text, heading: headings > 0})
		}
		buf.Reset()
	}

	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			name := strings.ToLower(t.Name.Local)
			switch {
			case name == "script" || name == "style":
				if err := d.Skip(); err != nil {
					return "", nil, err
				}
			case name == "head":
				inHead = true
			case name == "title":
				inTitle = inHead
			case blockElements[name]:
				flush()
				if isHeading(name) {
					headings++
				}
			}
		case xml.EndElement:
			name := strings.ToLower(t.Name.Local)
			switch {
			case name == "head":
				inHead = false
			case name == "title":
				inTitle = false
			case blockElements[name]:
				flush()
				if isHeading(name) && headings > 0 {
					headings--
				}
			}
		case xml.CharData:
			switch {
			case inTitle:
				title += string(t)
			case !inHead:
				buf.Write(t)
			}
		}
	}
	flush()
	return strings.Join(strings.Fields(title), " "), blocks, nil
}

// split cuts the blocks of one document into chapters. The Source of the
// chapters is left empty.
func split(title string, blocks []block) []corpus.Chapter {
	var starts []int
	for i, b := range blocks {
		if _, ok := chapterNumber(b.text); ok && (b.heading || i == 0) {
			starts = append(starts, i)
		}
	}
	if len(starts) == 0 {
		// Some books name the chapter only in the document title.
		if n, ok := chapterNumber(title); ok {
			return []corpus.Chapter{{Number: n, Title: title, Text: join(blocks)}}
		}
		return nil
	}

	var chapters []corpus.Chapter
	for i, start := range starts {
		end := len(blocks)
		if i+1 < len(starts) {
			end = starts[i+1]
		}
		n, _ := chapterNumber(blocks[start].text)
		chapters = append(chapters, corpus.Chapter{
			Number: n,
			Title:  blocks[start].text,
			Text:   join(blocks[start+1 : end]),
		})
	}
	return chapters
}

// chapterNumber returns the number in a chapter heading, and false if text
// is not one.
func chapterNumber(text string) (int, bool) {
	if len(text) > maxHeadingLen {
		return 0, false
	}
	m := chapterHeading.FindStringSubmatch(text)
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	return n, err == nil
}

func join(blocks []block) string {
	parts := make([]string, len(blocks))
	for i, b := range blocks {
		parts[i] = b.text
	}
	return strings.Join(parts, "\n\n")
}

func chars(blocks []block) int {
	n := 0
	for _, b := range blocks {
		n += len(b.text)
	}
	return n
}
