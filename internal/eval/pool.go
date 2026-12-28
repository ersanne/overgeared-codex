package eval

import (
	"cmp"
	"slices"
	"strings"

	"overgeared-codex/internal/textmatch"
)

// Run is what one extraction run claims about a chapter.
type Run struct {
	Name   string
	Claims []Claim
	// Unscored counts the values and links that Claims leaves out.
	Unscored int
}

// Unplaced counts the values that the run gave a quote for which the
// chapter holds, but which does not hold the value as the run wrote it.
func (r Run) Unplaced() int {
	n := 0
	for _, c := range r.Claims {
		if c.Kind == Value && !c.Unsupported && c.Len == 0 {
			n++
		}
	}
	return n
}

// Candidate is an item put before the reviewer: one claim, however many
// runs made it and in whichever words.
type Candidate struct {
	// Item is the claim as the answer key holds it, or as the first run
	// that made it worded it.
	Item
	// Attributes and Values list the wordings the runs used.
	Attributes []string
	Values     []string
	// Runs names the runs that made the claim.
	Runs []string
	// Verdict, Source and the fields after them are those of the judgment
	// on the item. Without one, Verdict is empty, or Right with the source
	// Implied for two names that other alias judgments put in one entity.
	Verdict         string
	Source          string
	WrongAttributes []string
	Model           string
	Note            string
	Check           bool
	// Evidence is the quote a run gave for the claim.
	Evidence []textmatch.Span

	at int // where the claim belongs in the chapter
}

// Pool merges the claims of the runs and the judgments of the answer key
// into one list of candidates, in the order of the chapter. It leaves out
// unsupported claims, which need no judgment.
func (g *Gold) Pool(runs []Run, text textmatch.Text) []Candidate {
	var pool []Candidate
	var keys []string
	byKey := map[string]int{}
	add := func(key string, it Item) *Candidate {
		i, ok := byKey[key]
		if !ok {
			i = len(pool)
			byKey[key] = i
			pool = append(pool, Candidate{Item: it})
			keys = append(keys, key)
		}
		return &pool[i]
	}

	// The answer key comes first, so that a candidate shows the item the
	// way the reviewer judged it.
	for _, j := range g.Judgments {
		add(g.key(j.Item), j.Item)
	}

	// The values that have a place in the chapter come before those
	// without one, which join them as they do in the answer key. Here they
	// can also join a value that no one has judged yet, unless the reviewer
	// already judged them on their own.
	placed := places{}
	for _, unplaced := range []bool{false, true} {
		for _, run := range runs {
			for _, claim := range run.Claims {
				if claim.Unsupported || unplaced != (claim.Kind == Value && claim.Len == 0) {
					continue
				}
				key := g.key(claim.Item)
				if _, judged := byKey[key]; unplaced && !judged {
					if k, ok := placed.find(g.wording(claim.Item)); ok {
						key = k
					}
				}
				c := add(key, claim.Item)
				if !slices.Contains(c.Runs, run.Name) {
					c.Runs = append(c.Runs, run.Name)
				}
				if c.Evidence == nil {
					c.Evidence = claim.Evidence
				}
				c.Attributes = appendWording(c.Attributes, claim.Attribute)
				c.Values = appendWording(c.Values, claim.Value)
			}
		}
		if unplaced {
			break
		}
		for i, c := range pool {
			if c.Kind == Value && c.Len > 0 {
				placed.add(g.wording(c.Item), keys[i])
			}
		}
	}

	for i := range pool {
		c := &pool[i]
		c.Attributes = appendWording(c.Attributes, c.Attribute)
		c.Values = appendWording(c.Values, c.Value)
		if j, ok := g.Judgment(c.Item); ok {
			c.Verdict, c.Source, c.WrongAttributes = j.Verdict, j.Source, j.WrongAttributes
			c.Model, c.Note, c.Check = j.Model, j.Note, j.Check
		}
		if c.Verdict == "" && c.Source == "" && g.Verdict(c.Item) == Right {
			c.Verdict, c.Source = Right, Implied
		}
		c.at = position(*c, text)
	}
	slices.SortStableFunc(pool, func(a, b Candidate) int { return cmp.Compare(a.at, b.at) })
	return pool
}

// Pending reports whether a person still has to look at the candidate.
func (c Candidate) Pending() bool {
	return Judgment{Verdict: c.Verdict, Source: c.Source, WrongAttributes: c.WrongAttributes, Check: c.Check}.Pending()
}

// position returns where in the chapter a candidate belongs: at its value,
// else at its quote, else at the first mention of its subject, else at the
// end.
func position(c Candidate, text textmatch.Text) int {
	if span, ok := c.Span(); ok {
		return span.Start
	}
	if len(c.Evidence) > 0 {
		return c.Evidence[0].Start
	}
	if at := strings.Index(text.Norm, textmatch.Normalize(c.Subject)); at >= 0 {
		return at
	}
	return len(text.Norm)
}

// appendWording adds a wording unless the list has it, whatever its case
// and spacing.
func appendWording(list []string, wording string) []string {
	if strings.TrimSpace(wording) == "" {
		return list
	}
	n := textmatch.Normalize(wording)
	for _, have := range list {
		if textmatch.Normalize(have) == n {
			return list
		}
	}
	return append(list, wording)
}
