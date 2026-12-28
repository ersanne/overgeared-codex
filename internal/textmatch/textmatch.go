// Package textmatch finds quotes and values in a chapter text while
// ignoring differences in typography, spacing and case.
package textmatch

import (
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Typography that a model tends to change when it copies a quote.
var typography = map[rune]string{
	'\u2018': "'", '\u2019': "'",
	'\u201c': `"`, '\u201d': `"`,
	'\u2013': "-", '\u2014': "-",
	'\u2026': "...",
}

// broken is what is left of quotation marks and dashes in chapters whose source
// was decoded wrongly: an apostrophe and one of these characters. Models quote
// such a passage with the mark that was meant.
var broken = map[rune]string{
	'\u0098': "'", '\u0099': "'",
	'\u009c': `"`, '\u009d': `"`,
	'\u201d': "-",
}

// Normalize removes differences in typography, spacing and case, so that a
// quote still matches the text it was copied from.
func Normalize(s string) string {
	return NewText(s).Norm
}

// Text is a text prepared for matching.
type Text struct {
	// Original is the text as given.
	Original string
	// Norm is the normalized text. Spans and offsets refer to it.
	Norm string
	// origin[i] is the offset in Original of the character behind Norm[i].
	origin []int
}

// NewText prepares original for matching.
func NewText(original string) Text {
	var (
		norm   strings.Builder
		origin []int
		space  = -1 // offset of pending whitespace, or -1
		done   = -1 // offset of a character that the one before it covers, or -1
	)
	put := func(s string, at int) {
		norm.WriteString(s)
		for range len(s) {
			origin = append(origin, at)
		}
	}
	for at, r := range original {
		if at == done {
			continue
		}
		if unicode.IsSpace(r) {
			if space < 0 {
				space = at
			}
			continue
		}
		if space >= 0 && norm.Len() > 0 {
			put(" ", space)
		}
		space = -1
		if r == '\'' {
			next, _ := utf8.DecodeRuneInString(original[at+1:])
			if s, ok := broken[next]; ok {
				put(s, at)
				done = at + 1
				continue
			}
		}
		if s, ok := typography[r]; ok {
			put(s, at)
		} else {
			put(string(unicode.ToLower(r)), at)
		}
	}
	return Text{Original: original, Norm: norm.String(), origin: origin}
}

// Span is a passage of a normalized text, from Start up to End.
type Span struct {
	Start, End int
}

// Overlaps reports whether s and o share a character.
func (s Span) Overlaps(o Span) bool {
	return s.Start < o.End && o.Start < s.End
}

// OriginalSpan returns the passage of Original that s covers.
func (t Text) OriginalSpan(s Span) (start, end int) {
	if s.Start >= s.End || s.End > len(t.origin) {
		return 0, 0
	}
	start = t.origin[s.Start]
	last := t.origin[s.End-1]
	_, size := utf8.DecodeRuneInString(t.Original[last:])
	return start, last + size
}

// NormSpan returns the span that covers the passage of Original from start
// up to end.
func (t Text) NormSpan(start, end int) Span {
	return Span{sort.SearchInts(t.origin, start), sort.SearchInts(t.origin, end)}
}

// A part of a joined quote must be at least this long. Shorter fragments
// occur in any text by chance.
const minPart = 12

// Locate returns the passages of the text that make up quote, in the order
// of the quote, or nil if the text does not hold all of it. A quote may be
// cut short or join passages that are apart in the text: Locate takes the
// longest passage that starts the quote, then the longest that starts the
// rest, and so on, and ignores punctuation between the passages and at the
// end.
func (t Text) Locate(quote string) []Span {
	rest := Normalize(quote)
	if rest == "" {
		return nil
	}
	if at := strings.Index(t.Norm, rest); at >= 0 {
		return []Span{{at, at + len(rest)}}
	}
	var spans []Span
	for rest != "" {
		n, at := len(rest), -1
		for n > 0 {
			if at = strings.Index(t.Norm, rest[:n]); at >= 0 {
				break
			}
			_, size := utf8.DecodeLastRuneInString(rest[:n])
			n -= size
		}
		if n < minPart {
			return nil
		}
		spans = append(spans, Span{at, at + n})
		rest = strings.TrimLeftFunc(rest[n:], func(r rune) bool {
			return unicode.IsSpace(r) || unicode.IsPunct(r)
		})
	}
	return spans
}

// Contains reports whether the text holds s as one passage.
func (t Text) Contains(s string) bool {
	s = Normalize(s)
	return s != "" && strings.Contains(t.Norm, s)
}

// FindToken returns the span of the first occurrence of token inside within
// that starts at or after from and is not part of a longer word or number,
// and false if there is none.
func (t Text) FindToken(token string, within Span, from int) (Span, bool) {
	token = Normalize(token)
	if token == "" {
		return Span{}, false
	}
	for at := max(from, within.Start); at+len(token) <= within.End; at++ {
		i := strings.Index(t.Norm[at:within.End], token)
		if i < 0 {
			break
		}
		at += i
		if t.boundary(at, -1, token[0]) && t.boundary(at+len(token)-1, +1, token[len(token)-1]) {
			return Span{at, at + len(token)}, true
		}
	}
	return Span{}, false
}

// boundary reports whether the character next to position at, in direction
// dir, does not continue the word or number that edge belongs to.
func (t Text) boundary(at, dir int, edge byte) bool {
	if !isWord(edge) {
		return true
	}
	next := at + dir
	if next < 0 || next >= len(t.Norm) {
		return true
	}
	c := t.Norm[next]
	if isWord(c) || c >= utf8.RuneSelf {
		return false
	}
	// "1" is not a number of its own in "1,050" or "1.5".
	if isDigit(edge) && (c == ',' || c == '.') {
		after := next + dir
		return after < 0 || after >= len(t.Norm) || !isDigit(t.Norm[after])
	}
	return true
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func isWord(c byte) bool { return isDigit(c) || c >= 'a' && c <= 'z' }

var (
	number    = regexp.MustCompile(`\d[\d,.]*`)
	cardinals = []string{"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten", "eleven", "twelve"}
	ordinals  = []string{"", "first", "second", "third", "fourth", "fifth", "sixth", "seventh", "eighth", "ninth", "tenth", "eleventh", "twelfth"}
)

// ValueForms returns the forms in which a chapter may write a value, the
// likeliest first: the value as given, the value without the sign of a
// change that the chapter states in words ("fell by 100" for "-100"), its
// number alone ("level 80" for "around 80"), and that number as an ordinal
// or spelled out ("16th", "five", "fifth").
func ValueForms(value string) []string {
	value = strings.TrimSpace(value)
	forms := []string{value}
	add := func(form string) {
		if form != "" && !slices.Contains(forms, form) {
			forms = append(forms, form)
		}
	}
	add(strings.TrimLeft(value, "+-"))
	core := strings.TrimRight(number.FindString(value), ",.")
	add(core)
	if n, err := strconv.Atoi(core); err == nil {
		suffix := "th"
		switch {
		case n%100 >= 11 && n%100 <= 13:
		case n%10 == 1:
			suffix = "st"
		case n%10 == 2:
			suffix = "nd"
		case n%10 == 3:
			suffix = "rd"
		}
		add(core + suffix)
		if n < len(cardinals) {
			add(cardinals[n])
			add(ordinals[n])
		}
	}
	return forms
}
