package novel

import (
	"fmt"
	"slices"
	"strings"
)

// Problems that the checks find and that later stages act on.
const (
	// NameProblem marks an entity whose name the chapter does not hold.
	NameProblem = "name not in chapter"
	// EvidenceProblem marks an event whose quote the chapter does not hold.
	EvidenceProblem = "evidence not in chapter"
	// SelfProblem marks an event that ties an entity to itself.
	SelfProblem = "subject and object are the same"
	// RecipeProblem marks a tie to an item that the quote says how to make.
	RecipeProblem = "item link on a quote about how the item is made"
	// QuotedProblem marks words in quotation marks that are filed as
	// narration. The fact is stated, but by a character.
	QuotedProblem = "quoted words filed as narration"
)

// AliasProblem marks an alias that the chapter does not hold.
func AliasProblem(alias string) string { return fmt.Sprintf("alias %q not in chapter", alias) }

// ValueProblem marks a value that the quote of its event does not hold.
func ValueProblem(value string) string { return fmt.Sprintf("value %q not in evidence", value) }

// SignProblem marks an amount that the quote says is taken away and that has
// no minus sign.
func SignProblem(value string) string {
	return fmt.Sprintf("reduction %q without a minus sign", value)
}

// KindProblem marks an event whose object is of a kind that does not fit.
func KindProblem(event, kind string) string {
	return fmt.Sprintf("object of %s event is of kind %s", event, kind)
}

// Doubtful reports whether a problem of an event puts the fact itself in
// doubt, so that it does not count towards what is known about an entity.
// The other problems break a convention of the prompt or leave something out,
// and the fact stands.
func Doubtful(problems []string) bool {
	return slices.ContainsFunc(problems, func(p string) bool {
		switch {
		case p == EvidenceProblem, p == SelfProblem, p == RecipeProblem:
			return true
		case strings.HasPrefix(p, "value ") && strings.HasSuffix(p, " not in evidence"):
			return true
		case strings.HasPrefix(p, "reduction "):
			return true
		}
		// Places and monsters can lead or be served.
		return strings.HasPrefix(p, "object of ") && !strings.HasPrefix(p, "object of affiliation ")
	})
}
