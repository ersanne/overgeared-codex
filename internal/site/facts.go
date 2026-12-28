package site

import (
	"math"
	"regexp"
	"slices"
	"strings"

	"overgeared-codex/internal/codex"
	"overgeared-codex/internal/novel"
)

const (
	// longestLine and shortestLine bound the words that say who or what an
	// entity is. A line that was the whole description can be shorter.
	longestLine  = 9
	shortestLine = 3
	// soon is how many chapters after the first line a better one can come from.
	soon = 20
	// longestValue bounds the words of a value. A longer one is a sentence of
	// the novel, such as the reward of a quest, and no number or rating.
	longestValue = 5
)

// facts returns what c says without its sentences: what the events hold in
// their fields, and one line for each entity in place of a description from
// every chapter. An event that is only a sentence is left out, and so is one
// that did not happen and an entity without a name that no event is about.
// Doing it again changes nothing.
func facts(c *codex.Codex, last int) *codex.Codex {
	part := *c
	part.Events = nil
	about := map[int64]bool{}
	for _, e := range c.Events {
		if e.Type == "status" && e.LooksBack() && e.Time == "now" {
			// Only the sentence tells that it is from before the chapter.
			e.Time = "past"
		}
		e.Summary, e.Evidence = "", ""
		e.Values = slices.DeleteFunc(slices.Clone(e.Values), func(v novel.Value) bool { return len(strings.Fields(v.Value)) > longestValue })
		if e.Time == "hypothetical" || e.Object == "" && len(e.Values) == 0 && (e.Type != "status" || e.Label == "") {
			continue
		}
		part.Events = append(part.Events, e)
		for _, id := range []int64{e.SubjectID, e.ObjectID, e.OwnerID, e.SpeakerID} {
			about[id] = true
		}
	}

	lines := linesOf(c, last)
	part.Listed = nil
	for _, l := range c.Listed {
		l.Description = lines[l.ID]
		if l.Named || l.Is != "" || about[l.ID] {
			part.Listed = append(part.Listed, l)
		}
	}
	return &part
}

// linesOf returns a line for each entity, by the number of the mention that it
// comes from. It is taken from the chapters soon after the first one that has a
// line, so that a reader does not wait long for it. Of these it is the one that
// shares most with the others, because a single one is often about a scene.
func linesOf(c *codex.Codex, last int) map[int64]string {
	described := map[int64]string{}
	for _, l := range c.Listed {
		described[l.ID] = l.Description
	}
	type candidate struct {
		id    int64
		line  string
		what  bool
		words []string
	}
	lines := map[int64]string{}
	entities, _ := c.Book().Entities(last)
	for _, e := range entities {
		var all []candidate
		in := map[string]int{} // in how many lines a word is
		for _, id := range e.Mentions {
			s := line(described[id])
			if s == "" {
				continue
			}
			if len(all) > 0 && codex.Chapter(id) > codex.Chapter(all[0].id)+soon {
				break
			}
			words := longWord.FindAllString(strings.ToLower(s), -1)
			slices.Sort(words)
			words = slices.Compact(words)
			for _, w := range words {
				in[w]++
			}
			all = append(all, candidate{id, s, saysWhat.MatchString(s), words})
		}
		best, most := -1, 0.0
		for i, l := range all {
			sum := 0
			for _, w := range l.words {
				sum += in[w]
			}
			score := float64(sum) / math.Sqrt(float64(max(1, len(l.words))))
			if best < 0 || l.what && !all[best].what || l.what == all[best].what && score > most {
				best, most = i, score
			}
		}
		if best >= 0 {
			lines[all[best].id] = all[best].line
		}
	}
	return lines
}

var (
	// saysWhat fits "A knight of ..." and "Osric's sister", and not "Mentioned
	// as ...".
	saysWhat = regexp.MustCompile(`^(An?|The|One of|[A-Z]\S*['’]s?) `)
	longWord = regexp.MustCompile(`\pL{4,}`)
	// clause is where the main part of a description can end.
	clause = regexp.MustCompile(`[,;:.] | (who|whom|whose|which|that|where|when|while|but|after|before|because|until|as) `)
	// dangling fits what cannot end there, as in "The title by which ...".
	dangling = regexp.MustCompile(` (a|an|the|about|at|by|for|from|in|into|of|on|over|than|through|to|under|with|is|are|was|were|be)$`)
)

// line returns the main part of a description, or nothing if that is too long.
func line(description string) string {
	s := strings.TrimSuffix(strings.TrimSpace(description), ".")
	for _, at := range clause.FindAllStringIndex(s, -1) {
		if main := s[:at[0]]; len(strings.Fields(main)) >= shortestLine && !dangling.MatchString(main) {
			s = main
			break
		}
	}
	if len(strings.Fields(s)) > longestLine {
		return ""
	}
	return s
}
