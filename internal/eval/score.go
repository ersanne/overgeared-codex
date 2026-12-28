package eval

import (
	"strconv"
	"strings"

	"overgeared-codex/internal/textmatch"
)

// Count is how a run did on the items of one kind.
type Count struct {
	// Right, Wrong and Unjudged count the distinct claims of the run by
	// their verdict in the answer key.
	Right, Wrong, Unjudged int
	// Needed counts the right items of the answer key that a run can be
	// expected to find, and Missed those among them that it did not.
	Needed, Missed int
}

// Precision is the share of the run's judged claims that are right. It is
// false when no claim is judged.
func (c Count) Precision() (float64, bool) {
	if c.Right+c.Wrong == 0 {
		return 0, false
	}
	return float64(c.Right) / float64(c.Right+c.Wrong), true
}

// Recall is the share of the needed items that the run found. It is false
// when the answer key needs none.
func (c Count) Recall() (float64, bool) {
	if c.Needed == 0 {
		return 0, false
	}
	return float64(c.Needed-c.Missed) / float64(c.Needed), true
}

// Score is how a run did, by kind of item.
type Score map[string]Count

// Add adds the counts of o to s.
func (s Score) Add(o Score) {
	for kind, c := range o {
		sum := s[kind]
		sum.Right += c.Right
		sum.Wrong += c.Wrong
		sum.Unjudged += c.Unjudged
		sum.Needed += c.Needed
		sum.Missed += c.Missed
		s[kind] = sum
	}
}

// Score compares the claims of a run about the chapter with the answer key.
//
// Without a judgment, a name is right if the chapter holds it and wrong if
// not, and a value or link whose quote the chapter does not hold is wrong. A
// value that its quote does not hold as written, and that stands for no
// value of the key that has a place, counts toward precision only: the key
// cannot tell whether another run found the same one. Recall counts the
// right values of one subject at one place as one fact, and so the right
// links that differ only in time, and names that differ only in a label. Aliases are counted as the links that tie the names
// of an entity together, so that it does not matter which pairs of names a
// run or the reviewer happened to state.
func (g *Gold) Score(claims []Claim, text textmatch.Text) Score {
	score := Score{}
	found := map[string]bool{}
	seen := map[string]bool{}
	tied := newSets()

	for _, c := range claims {
		key := g.key(c.Item)
		verdict := g.Verdict(c.Item)
		switch {
		case c.Unsupported:
			verdict = Wrong
		case verdict == "" && c.Kind == Name:
			verdict = nameVerdict(c.Subject, text)
		}

		// A run can make a claim twice, and can give one value under
		// several attributes, of which some may be wrong.
		id := join(key, verdict)
		if seen[id] {
			continue
		}
		seen[id] = true

		n := score[c.Kind]
		switch {
		case verdict == Right && c.Kind == Alias:
			tied.union(textmatch.Normalize(c.Subject), textmatch.Normalize(c.Object))
		case verdict == Right:
			found[key] = true
			n.Right++
		case verdict == Wrong:
			n.Wrong++
		default:
			n.Unjudged++
		}
		score[c.Kind] = n
	}

	// Several right items can state one fact, of which a run gives only one.
	// A number can pass both for a value and for a change, a value or a link
	// both for now and for the past, and a name can come with or without
	// its label. Finding any of them finds the fact.
	type fact struct {
		kind  string
		found bool
	}
	facts := map[string]*fact{}
	for _, j := range g.Judgments {
		if j.Verdict != Right || j.Kind == Alias || j.Kind == Value && j.Len == 0 {
			continue
		}
		var id string
		switch it := j.Item; it.Kind {
		case Value:
			id = join(Value, g.entity(it.Subject), strconv.Itoa(it.At))
		case Link:
			it.Subject, it.Object, it.Time = g.entity(it.Subject), g.entity(it.Object), ""
			id = g.ownKey(it)
		default:
			id = join(it.Kind, bareName(it.Subject))
		}
		f := facts[id]
		if f == nil {
			f = &fact{kind: j.Kind}
			facts[id] = f
		}
		f.found = f.found || found[g.ownKey(j.Item)]
	}
	for _, f := range facts {
		n := score[f.kind]
		n.Needed++
		if !f.found {
			n.Missed++
		}
		score[f.kind] = n
	}

	for _, names := range g.entities() {
		// The reserved name of a narrator is not one a chapter uses, so
		// no run can list it as an alias.
		parts := map[string]bool{}
		members := 0
		for _, name := range names {
			if name != narrator {
				members++
				parts[tied.find(name)] = true
			}
		}
		if members < 2 {
			continue
		}
		n := score[Alias]
		n.Needed += members - 1
		n.Right += members - len(parts)
		n.Missed += len(parts) - 1
		score[Alias] = n
	}
	return score
}

// entity returns the bare name of the entity that name stands for.
func (g *Gold) entity(name string) string {
	if canon := g.canon(name); canon != textmatch.Normalize(name) {
		return bareName(canon)
	}
	return bareName(g.canon(bareName(name)))
}

// bareName returns a name without the article before it and the word after
// it that says what it names.
func bareName(name string) string {
	name = textmatch.Normalize(name)
	if name == narrator {
		return name
	}
	name = strings.TrimPrefix(name, "the ")
	for _, label := range []string{" skill", " title", " class"} {
		name = strings.TrimSuffix(name, label)
	}
	return name
}
