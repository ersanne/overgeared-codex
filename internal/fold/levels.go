package fold

import (
	"regexp"
	"strconv"
	"strings"

	"overgeared-codex/internal/textmatch"
)

// wholeNumber is a number without hedge, with or without separators between
// the thousands. A level can be below zero.
var wholeNumber = regexp.MustCompile(`^-?(\d+|\d{1,3}(,\d{3})+)$`)

// Exact returns the number that the statement gives, and false unless it
// states a plain whole number as fact: a change, what a character claims, a
// vague value such as "over 70" and a value in words are none.
func (s Statement) Exact() (int, bool) {
	value := strings.TrimSpace(s.Value)
	if s.Change || s.Claim() || vague.MatchString(value) || !wholeNumber.MatchString(value) {
		return 0, false
	}
	n, err := strconv.Atoi(strings.ReplaceAll(value, ",", ""))
	if err != nil {
		return 0, false
	}
	return n, true
}

// signed is a whole number with or without a sign.
var signed = regexp.MustCompile(`^[+-]?(\d+|\d{1,3}(,\d{3})+)$`)

// counted are the amounts that chapters write as words, as in "gained four
// levels".
var counted = map[string]int{
	"one": 1, "two": 2, "three": 3, "four": 4, "five": 5,
	"six": 6, "seven": 7, "eight": 8, "nine": 9, "ten": 10,
}

// amount returns the number by which the statement says that the entity itself
// is different, and false if it says none.
func (s Statement) amount() (int, bool) {
	value := strings.TrimSpace(s.Value)
	if n, ok := counted[strings.ToLower(value)]; ok && s.Lasting && !s.Claim() {
		return n, true
	}
	if !s.Lasting || s.Claim() || !signed.MatchString(value) {
		return 0, false
	}
	n, err := strconv.Atoi(strings.ReplaceAll(value, ",", ""))
	return n, err == nil
}

// Point is an exact level as a chapter states it.
type Point struct {
	Chapter int
	Level   int
	Event   int64
}

// Points returns the exact values of the attribute in the order of the
// chapters, one for each chapter that states any: the last one it states.
// Nothing lies between two points.
func (s Stat) Points() []Point {
	var points []Point
	for _, st := range s.History {
		n, ok := st.Exact()
		if !ok {
			continue
		}
		p := Point{Chapter: st.Chapter, Level: n, Event: st.Event}
		if len(points) > 0 && points[len(points)-1].Chapter == p.Chapter {
			points[len(points)-1] = p
			continue
		}
		points = append(points, p)
	}
	return points
}

// Level returns the level of the entity itself, or nil if no value of it is
// stated. A skill that several people have at levels of their own has no level
// of its own either.
func (s State) Level() *Stat {
	if all := s.AllLevels(); len(all) == 1 {
		return all[0]
	}
	return nil
}

// AllLevels returns the levels of the entity itself: one, or for a skill one
// for each owner whose version has a stated level.
func (s State) AllLevels() []*Stat {
	var all []*Stat
	for i := range s.Stats {
		if s.Stats[i].About.Name == "" && textmatch.Normalize(s.Stats[i].Attribute) == "level" {
			all = append(all, &s.Stats[i])
		}
	}
	return all
}

// Levels returns the exact levels of the entity itself, as Points does.
func (s State) Levels() []Point {
	if level := s.Level(); level != nil {
		return level.Points()
	}
	return nil
}
