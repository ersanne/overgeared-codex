package codex

import (
	"regexp"
	"strings"
)

// ago fits what says how long before the chapter something was, such as "over
// 100 years ago". Weeks and days are not in it, because they are part of what
// goes on.
var ago = regexp.MustCompile(`(?i)\b((?:(?:over|more than|about|around|nearly|almost|at least|less than) )?(?:(?:a|an|one|two|three|four|five|six|seven|eight|nine|ten|eleven|twelve|\d[\d,]*|half an?|several|a few|a couple of|many|some|dozens of|hundreds of|thousands of|one hundred|a hundred|a thousand) )?(?:years?|months?|decades?|century|centuries|generations?)) (?:ago|earlier)\b|\blong (?:ago|dead)\b|\blast year\b`)

// LooksBack reports whether an event is from before its chapter: the results
// say so, or its sentence tells how long ago it was.
func (e Event) LooksBack() bool { return e.Time == "past" || lookBack(e.Summary) != nil }

// lookBack finds in a sentence how long ago something was. A page asks this of
// every event, and few sentences hold one of the words without which the
// slower expression cannot fit.
func lookBack(summary string) []string {
	plain := strings.ToLower(summary)
	for _, word := range []string{" ago", " earlier", "long dead", "last year"} {
		if strings.Contains(plain, word) {
			return ago.FindStringSubmatch(summary)
		}
	}
	return nil
}

// Ago returns how long before its chapter an event was, such as "seven years",
// or an empty string if its sentence does not say.
func (e Event) Ago() string {
	m := lookBack(e.Summary)
	if m == nil {
		return ""
	}
	return strings.ToLower(m[1])
}
