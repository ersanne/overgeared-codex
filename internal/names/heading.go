package names

import (
	"slices"
	"strings"
	"unicode"

	"overgeared-codex/internal/textmatch"
)

// commonName returns the name that most mentions use. Two that differ only in
// case or typography count as one, and of these the most frequent is taken.
func commonName(mentions []Mention) string {
	name := mostCommon(mentions, func(m Mention) string { return textmatch.Normalize(m.Name) })
	var alike []Mention
	for _, m := range mentions {
		if textmatch.Normalize(m.Name) == name {
			alike = append(alike, m)
		}
	}
	return mostCommon(alike, func(m Mention) string { return m.Name })
}

// small are the words that a heading leaves in lower case.
var small = []string{"a", "an", "and", "as", "at", "by", "de", "for", "from", "in", "into", "la", "of", "on", "or", "the", "to", "von", "with"}

// heading writes a name with a capital at the start of each word that has none,
// and with plain apostrophes. The chapters write "hell" and "Hell", and "the
// smith’s hammer" and "The Smith's Hammer", as it comes.
func heading(name string) string {
	words := strings.Split(strings.NewReplacer("\u2018", "'", "\u2019", "'").Replace(name), " ")
	for i, word := range words {
		if i > 0 && slices.Contains(small, word) {
			continue
		}
		runes := []rune(word)
		// The first letter can follow a bracket or a quotation mark, but not a
		// digit, as in "2nd".
		at := slices.IndexFunc(runes, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) })
		if at >= 0 {
			runes[at] = unicode.ToUpper(runes[at])
			words[i] = string(runes)
		}
	}
	return strings.Join(words, " ")
}
