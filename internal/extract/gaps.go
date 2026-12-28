package extract

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"overgeared-codex/internal/corpus"
	"overgeared-codex/internal/novel"
	"overgeared-codex/internal/textmatch"
)

var (
	// windowLine starts a line of a status or item window that stands outside
	// the brackets of a system message.
	windowLine = regexp.MustCompile(`(?i)^(\*|(name|level|class|title|rating|grade|health|mana|strength|stamina|agility|dexterity|intelligence|attack power|defense|durability|weight|effects?|user restrictions?|conditions?( of use)?|difficulty|quest (clear )?(conditions|rewards?|failure)|(skill )?(mana )?(consumption|cost)|cooldown( time)?|duration)\b[^.!?]{0,40}:)`)
	// telling is what a message holds that is worth an event: a number, or a
	// word for what somebody has from now on.
	telling = regexp.MustCompile(`(?i)\d|\b(rating|has been (created|completed|generated|opened|applied|registered|learned|obtained|acquired)|have (learned|obtained|acquired|become|earned|joined|completed|failed)|quest|title|class|skill)\b`)
	// passing messages report the course of a fight or a purse, ask, or refuse.
	passing = regexp.MustCompile(`(?i)\?\W*$|\bdamage\b|\b(gold|silver|experience|exp)\b.*\b(acquired|obtained|gained|consumed|paid|received|lost)\b|\b(acquired|obtained|gained|consumed|paid|received|lost)\b.*\b(gold|silver|experience|exp)\b|\b(health|mana|stamina|durability)\b.*\b(recovered|restored|decreased|reduced|dropped|fallen|consumed)\b|\bunderstanding\b|\bremaining\b|\b(seconds?|minutes?) (left|until)\b|\b(too low|can['’]t|cannot|refused?|in progress)\b`)
)

// Gaps returns the lines of status windows and system messages in the chapter
// that no event quotes, each once. Lines about the course of a fight are not among them.
func Gaps(x novel.Extraction, chapter string) []string {
	text := textmatch.NewText(chapter)
	var quoted []textmatch.Span
	for _, e := range x.Events {
		quoted = append(quoted, text.Locate(e.Evidence)...)
	}
	var gaps []string
	at := 0
	for _, line := range strings.SplitAfter(chapter, "\n") {
		start := at
		at += len(line)
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "[") && !windowLine.MatchString(line) || !telling.MatchString(line) || passing.MatchString(line) {
			continue
		}
		span := text.NormSpan(start, at)
		if !slices.ContainsFunc(quoted, span.Overlaps) && !slices.Contains(gaps, line) {
			gaps = append(gaps, line)
		}
	}
	return gaps
}

// FillQuestion asks about the lines that the result of a chapter leaves out.
func FillQuestion(x novel.Extraction, ch corpus.Chapter, gaps []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "<chapter number=\"%d\">\n%s\n</chapter>\n\n", ch.Number, ch.Text)
	b.WriteString("This chapter was read before. These entities were listed:\n\n<listed>\n")
	for _, e := range x.Entities {
		fmt.Fprintf(&b, "%s (%s)\n", e.Name, e.Kind)
	}
	b.WriteString("</listed>\n\nThese facts were reported:\n\n<reported>\n")
	for _, e := range x.Events {
		fmt.Fprintf(&b, "%s: %s\n", e.Type, e.Summary)
	}
	b.WriteString("</reported>\n\nNo event quotes these lines of the chapter:\n\n<left_out>\n")
	for _, line := range gaps {
		b.WriteString(line + "\n")
	}
	b.WriteString("</left_out>\n\n")
	b.WriteString("Report only the events that the lines in <left_out> state and that <reported> does not have. " +
		"Name entities by their names in <listed>. In your entity list, give only entities that <listed> lacks. " +
		"A line that states nothing of lasting interest needs no event, so both lists can be empty.")
	return b.String()
}

// Fill asks the model about the lines that x leaves out and returns x with
// what it finds. What x holds keeps its place.
func (e Extractor) Fill(ctx context.Context, x novel.Extraction, ch corpus.Chapter, gaps []string) (novel.Extraction, novel.Usage, error) {
	var out novel.Output
	msg, err := e.model().Ask(ctx, systemPrompt, FillQuestion(x, ch, gaps), &out)
	if err != nil {
		return novel.Extraction{}, novel.Usage{}, err
	}
	usage := usageOf(msg)
	x = Recheck(join(x, out), ch.Text)
	x.Filled = true
	x.Usage.Add(usage)
	return x, usage, nil
}

// join adds to x what out holds and x does not.
func join(x novel.Extraction, out novel.Output) novel.Extraction {
	x.Entities, x.Events = slices.Clone(x.Entities), slices.Clone(x.Events)
	names := map[string]string{}
	for _, e := range x.Entities {
		names[textmatch.Normalize(e.Name)] = e.Name
	}
	for _, e := range out.Entities {
		if key := textmatch.Normalize(e.Name); names[key] == "" {
			names[key] = e.Name
			x.Entities = append(x.Entities, novel.CheckedEntity{Entity: e})
		}
	}
	listed := func(name string) string {
		if known := names[textmatch.Normalize(name)]; known != "" {
			return known
		}
		return name
	}
	type fact struct{ kind, subject, object, owner, evidence string }
	factOf := func(e novel.Event) fact {
		return fact{e.Type, e.Subject, e.Object, e.Owner, textmatch.Normalize(e.Evidence)}
	}
	known := map[fact]bool{}
	for _, e := range x.Events {
		known[factOf(e.Event)] = true
	}
	for _, e := range out.Events {
		e.Subject, e.Object, e.Owner, e.Speaker = listed(e.Subject), listed(e.Object), listed(e.Owner), listed(e.Speaker)
		if !known[factOf(e)] {
			known[factOf(e)] = true
			x.Events = append(x.Events, novel.CheckedEvent{Event: e})
		}
	}
	return x
}
