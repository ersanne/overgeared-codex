// Package eval scores extraction runs against an answer key that a person
// has judged.
//
// A run is broken down into items that can be compared exactly: the names
// it lists, the names it treats as one entity, the values it reports and
// the links it draws between entities. Free-text facts are not scored.
package eval

import (
	"slices"
	"strings"

	"overgeared-codex/internal/novel"
	"overgeared-codex/internal/textmatch"
)

// The kinds of items.
const (
	Name  = "name"  // Subject is a name the chapter gives
	Alias = "alias" // Subject and Object are two names of one entity
	Value = "value" // Subject has Value for Attribute
	Link  = "link"  // Subject and Object are linked by an event of Type
)

// Kinds lists the kinds in the order reports show them.
var Kinds = []string{Value, Link, Name, Alias}

// Verdicts of a judgment. A model can also be unsure.
const (
	Right  = "right"
	Wrong  = "wrong"
	Unsure = "unsure"
)

// The name the extraction prompt reserves for a first-person narrator whom
// the chapter does not name.
const narrator = "the narrator"

// What the fields of an item can hold.
var (
	// LinkTypes lists the event types whose subject and object make a link.
	LinkTypes = []string{"class", "title", "skill", "item", "affiliation", "combat"}
	Changes   = []string{"absolute", "delta"}
	Times     = []string{"now", "past", "hypothetical"}
	// Outcomes lists the values of a combat link, seen from its subject.
	Outcomes = []string{"won", "lost", "draw", "unresolved"}
)

// Item is one claim about a chapter.
type Item struct {
	Kind    string `json:"kind"`
	Subject string `json:"subject"`
	Object  string `json:"object,omitempty"`
	// Type is the event type of a link.
	Type string `json:"type,omitempty"`
	// Attribute names what a value measures. Runs word it differently, so
	// it is shown to the reviewer but does not identify the value.
	Attribute string `json:"attribute,omitempty"`
	// Value is the value as the chapter writes it, or the outcome of a
	// combat link.
	Value string `json:"value,omitempty"`
	// Change is "absolute" or "delta" for a value.
	Change string `json:"change,omitempty"`
	Time   string `json:"time,omitempty"`
	// At and Len locate a value in the normalized chapter text, from its
	// first digit, or from its start if it has none. Len is 0 when the
	// quote that the run gave does not hold the value as written.
	At  int `json:"at,omitempty"`
	Len int `json:"len,omitempty"`
}

// Span returns where the chapter holds the value, and false if the value
// has no place.
func (it Item) Span() (textmatch.Span, bool) {
	return textmatch.Span{Start: it.At, End: it.At + it.Len}, it.Len > 0
}

// Claim is an item as one run made it.
type Claim struct {
	Item
	// Evidence is where the chapter holds the quote the run gave. It is
	// empty for a name or an alias, which come without a quote.
	Evidence []textmatch.Span
	// Unsupported marks a value or link whose quote the chapter does not
	// hold. Such a claim cannot be traced to the text, so it is wrong
	// without a judgment.
	Unsupported bool
}

// change files a value the way the answer key does, which makes no difference
// between what an entity gains and what an item or a skill gives.
func change(v novel.Value) string {
	if v.Amount() {
		return "delta"
	}
	return "absolute"
}

// Claims breaks the result of a run for one chapter down into items.
// unscored counts the values and links left out because they involve an
// entity the chapter does not name: runs describe such entities in their
// own words, so their claims cannot be matched.
func Claims(x novel.Extraction, text textmatch.Text) (claims []Claim, unscored int) {
	unnamed := map[string]bool{}
	for _, e := range x.Entities {
		if n := textmatch.Normalize(e.Name); !e.Named && n != narrator {
			unnamed[n] = true
		}
	}

	for _, e := range x.Entities {
		if !e.Named {
			continue
		}
		claims = append(claims, Claim{Item: Item{Kind: Name, Subject: e.Name}})
		for _, alias := range e.Aliases {
			if textmatch.Normalize(alias) == textmatch.Normalize(e.Name) {
				// The same name in other typography is no second name.
				continue
			}
			claims = append(claims,
				Claim{Item: Item{Kind: Name, Subject: alias}},
				Claim{Item: Item{Kind: Alias, Subject: e.Name, Object: alias}})
		}
	}

	for _, e := range x.Events {
		evidence := text.Locate(e.Evidence)
		subjectUnnamed := unnamed[textmatch.Normalize(e.Subject)]
		outcome := ""
		for _, v := range e.Values {
			if e.Type == "combat" && textmatch.Normalize(v.Attribute) == "outcome" {
				outcome = v.Value
				continue
			}
			if subjectUnnamed {
				unscored++
				continue
			}
			it := Item{Kind: Value, Subject: e.Subject, Attribute: v.Attribute, Value: v.Value, Change: change(v), Time: e.Time}
			if span, ok := locateValue(text, evidence, v.Attribute, v.Value); ok {
				it.At, it.Len = Anchor(text, span)
			}
			claims = append(claims, Claim{it, evidence, evidence == nil})
		}
		if e.Object == "" || !slices.Contains(LinkTypes, e.Type) {
			continue
		}
		if subjectUnnamed || unnamed[textmatch.Normalize(e.Object)] {
			unscored++
			continue
		}
		claims = append(claims, Claim{
			Item{Kind: Link, Type: e.Type, Subject: e.Subject, Object: e.Object, Value: outcome, Time: e.Time},
			evidence, evidence == nil,
		})
	}
	return claims, unscored
}

// Anchor returns the position that identifies a value found at span: from
// its first digit, so that "+10", "10" and "about 10" name the same place.
func Anchor(text textmatch.Text, span textmatch.Span) (at, length int) {
	start := span.Start
	if i := strings.IndexAny(text.Norm[span.Start:span.End], "0123456789"); i > 0 {
		start += i
	}
	return start, span.End - start
}

// A value that stands before the label of its attribute, as in "more than
// 90 strength", is this many characters worse than one that follows it, as
// in "Strength: 90". It keeps the 1 of "Strength: 1 Stamina: 1" with the
// label before it.
const beforeLabel = 20

// locateValue finds the value inside the quoted evidence. Where the quote
// holds it more than once, it takes the occurrence closest to the label of
// the attribute, which tells the values of a line such as "Strength: 1
// Stamina: 1" apart.
func locateValue(text textmatch.Text, evidence []textmatch.Span, attribute, value string) (textmatch.Span, bool) {
	for _, token := range textmatch.ValueForms(value) {
		var best textmatch.Span
		bestCost := -1
		for _, quote := range evidence {
			labels := labelSpans(text, quote, attribute)
			for _, found := range occurrences(text, token, quote) {
				cost := len(text.Norm) // without a label, the first occurrence wins
				for _, label := range labels {
					switch {
					case found.Start >= label.End:
						cost = min(cost, found.Start-label.End)
					case found.End <= label.Start:
						cost = min(cost, label.Start-found.End+beforeLabel)
					default:
						cost = 0
					}
				}
				if bestCost < 0 || cost < bestCost {
					best, bestCost = found, cost
				}
			}
		}
		if bestCost >= 0 {
			return best, true
		}
	}
	return textmatch.Span{}, false
}

// labelSpans returns where the quote names the attribute: in full, or
// else by any of its longer words, since runs name an attribute more
// freely than the chapter does.
func labelSpans(text textmatch.Text, quote textmatch.Span, attribute string) []textmatch.Span {
	if spans := occurrences(text, attribute, quote); len(spans) > 0 {
		return spans
	}
	var spans []textmatch.Span
	for _, word := range strings.Fields(attribute) {
		if len(word) >= 3 {
			spans = append(spans, occurrences(text, word, quote)...)
		}
	}
	return spans
}

// occurrences returns every place inside within where token stands on its
// own.
func occurrences(text textmatch.Text, token string, within textmatch.Span) []textmatch.Span {
	var all []textmatch.Span
	for from := within.Start; ; {
		span, ok := text.FindToken(token, within, from)
		if !ok {
			return all
		}
		all = append(all, span)
		from = span.Start + 1
	}
}
