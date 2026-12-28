package companion

import (
	"fmt"
	"slices"
	"strings"

	"overgeared-codex/internal/codex"
	"overgeared-codex/internal/novel"
)

// shownValues is how many values a sentence made from an event holds.
const shownValues = 4

// Said returns the sentence of an event with links to the entities in it. An
// event of a source without sentences gets one from its fields.
func (v *view) Said(e codex.Event) []segment {
	return said(e, v.known.name(e.SubjectID, e.Subject), v.known.name(e.ObjectID, e.Object))
}

func said(e codex.Event, subject, object refView) []segment {
	if e.Summary != "" {
		return linked(e.Summary, subject, object)
	}
	return stated(e, subject, object)
}

// stated puts the fields of an event into words.
func stated(e codex.Event, subject, object refView) []segment {
	one, other := segment{subject.Text, subject.ID}, segment{object.Text, object.ID}
	var all []segment
	say := func(parts ...any) {
		for _, p := range parts {
			switch p := p.(type) {
			case segment:
				all = append(all, p)
			case string:
				all = append(all, segment{Text: p})
			}
		}
	}
	switch {
	case e.Type == "combat" && object.Text != "":
		switch outcomeOf(e.Values) {
		case "won":
			say(one, " beats ", other)
		case "lost":
			say(one, " loses to ", other)
		case "draw":
			say(one, " and ", other, " fight to a draw")
		default:
			say(one, " fights ", other)
		}
		return all
	case e.Type == "comparison" && object.Text != "":
		switch e.Label {
		case "stronger", "weaker":
			say(one, " is "+e.Label+" than ", other)
		case "equal":
			say(one, " is as strong as ", other)
		default:
			say(one, " is compared with ", other)
		}
		return all
	case e.Type == "status":
		say(one, ": "+e.Label)
	case e.Type == "affiliation" && object.Text != "":
		say(one, ": "+tie(e), other)
	case slices.Contains(novel.LinkTypes, e.Type) && object.Text != "":
		verb := e.Change
		if verb == "" || verb == "none" || verb == "has" {
			verb = "has"
			if e.Time == "past" {
				verb = "had"
			}
		}
		if e.Type == "class" || e.Type == "title" {
			verb += " the " + e.Type
		}
		say(one, " "+verb+" ", other)
	default:
		say(one)
		if object.Text != "" {
			say(" and ", other)
		}
	}
	if values := worded(e.Values); values != "" {
		say(": " + values)
	}
	return all
}

// tie says what the subject of an affiliation is to its object.
func tie(e codex.Event) string {
	label := e.Label
	if label == "" {
		label = "on the side"
	}
	switch {
	case e.Change == "gains":
		label = "now " + label
	case e.Change == "loses":
		label = "no longer " + label
	case e.Time == "past":
		label = "once " + label
	}
	return label + " of "
}

// worded lists the values, the first ones if they are many.
func worded(values []novel.Value) string {
	var all []string
	for _, value := range values[:min(len(values), shownValues)] {
		all = append(all, value.Attribute+" "+value.Value)
	}
	if more := len(values) - len(all); more > 0 {
		all = append(all, fmt.Sprintf("%d more", more))
	}
	return strings.Join(all, ", ")
}
