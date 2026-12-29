package companion

import (
	"regexp"
	"strings"

	"overgeared-codex/internal/fold"
)

// introView says who somebody is: the class stated last, and what they are in
// the faction that the chapters tie them to most. It holds only what the
// narrator or the game system states.
type introView struct {
	// Class has an empty Text if none is stated.
	Class refView
	// Side is the faction, with an empty Text if there is none, Role what they
	// are there, and Article what the chapters put before its name.
	Side    refView
	Role    string
	Article string
}

func (v *view) intro(i int, s fold.State) *introView {
	var in introView
	if l, ok := latest(s.Has, "class"); ok && !l.Claim {
		in.Class = v.Link(l.To)
	}
	if sides := v.sides(i); len(sides) > 0 && !sides[0].Claim {
		in.Side, in.Role = v.Link(sides[0].To), v.places(i, true)[sides[0].To.Entity]
		in.Article = v.article(in.Side.Text)
	}
	if in.Class.Text == "" && in.Side.Text == "" {
		return nil
	}
	return &in
}

// standsAlone matches what follows a name that is not a part of a longer one or
// of what somebody is called, as in "the Lantern Guild" or "the Lantern king".
var standsAlone = regexp.MustCompile(`^(?:[.,;:!?)]|$| (?:and|or|of|in|on|at|who|whose|that|which|with|is|was|to|from|under|after|against|for|as|by)\b)`)

// article returns "the " if the descriptions mostly write a name with it, and
// nothing otherwise.
func (v *view) article(name string) string {
	with, all := 0, 0
	for _, l := range v.listed {
		before, rest, found := strings.Cut(strings.ToLower(l.Description), strings.ToLower(name))
		if !found || !standsAlone.MatchString(rest) {
			continue
		}
		all++
		if strings.HasSuffix(before, "the ") {
			with++
		}
	}
	if with*2 > all {
		return "the "
	}
	return ""
}

// sectionOf returns the part of the site that lists the entities of a kind.
func sectionOf(kind string) string {
	switch kind {
	case "character":
		return "characters"
	case "faction":
		return "factions"
	case "place":
		return "places"
	case "item":
		return "armory"
	}
	return "entities"
}
