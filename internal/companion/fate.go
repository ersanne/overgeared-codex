package companion

import (
	"regexp"
	"slices"
	"strings"

	"overgeared-codex/internal/codex"
	"overgeared-codex/internal/novel"
	"overgeared-codex/internal/textmatch"
)

// The labels of a state that say that somebody is dead, and that somebody who
// was dead is around again.
var (
	deadWords  = []string{"dead", "died", "killed", "deceased", "destroyed", "annihilated", "extinguished", "turned to ash", "beheaded", "soul destroyed", "soul annihilated"}
	aliveWords = []string{"alive", "alive again", "revived", "resurrected", "reborn", "respawned", "undead", "death knight", "lich"}
)

// fateView is the last word on the death of somebody.
type fateView struct {
	// Dead is the last chapter that says that they are dead, and 0 if they are
	// not dead as of the last word on it. DeadEvent is the event that says so.
	Dead      int
	DeadEvent int64
	// Before is true if they died before the chapter that first tells of it,
	// which Dead is then. Ago is how long before, if the chapter says.
	Before bool
	Ago    string
	// Told is the chapter that tells of an earlier death of somebody who was
	// dead before the chapters and came back in them, or 0.
	Told      int
	ToldEvent int64
	// Acts is the first later chapter in which something happens to them or by
	// them, or 0. How
	// they came back is for a chapter to say, so the pages do not.
	Acts      int
	ActsEvent int64
}

// Gone reports whether somebody is dead and nothing speaks against it.
func (f fateView) Gone() bool { return f.Dead > 0 && f.Acts == 0 }

// When says when somebody died in words that a chapter number follows.
func (f fateView) When() string {
	switch {
	case !f.Before:
		return "as of"
	case f.Ago != "":
		return f.Ago + " before"
	}
	return "in the past, told in"
}

// ends reports whether an event says that its subject is dead, as a fact that
// lasts.
func ends(e codex.Event) bool {
	return e.Type == "status" && !e.Doubtful() && e.Time != "hypothetical" && e.Temporary == "" && slices.Contains(deadWords, strings.ToLower(e.Label))
}

// fate returns what became of an entity.
func (k *known) fate(i int) fateView {
	var f fateView
	var told []codex.Event // the statements since the last life
	for _, e := range k.eventsOf(i) {
		if at, ok := k.owner[e.SubjectID]; !ok || at != i || e.Source == "speech" {
			continue
		}
		switch {
		case ends(e):
			// A look back at somebody who lives says nothing about now.
			if e.Time == "now" || len(told) == 0 && !k.lived(i, e) {
				told = append(told, e)
			}
		case e.Type == "status" && !e.Doubtful() && e.Time == "now" && e.Temporary == "" && slices.Contains(aliveWords, strings.ToLower(e.Label)):
			if len(told) > 0 && f.Told == 0 && k.before(i, told[0]) {
				f.Told, f.ToldEvent = told[0].Chapter, told[0].ID
			}
			told = nil
		}
	}
	if len(told) == 0 {
		return f
	}
	last := told[len(told)-1]
	if f.Before = k.before(i, told[0]); f.Before {
		last = told[0]
		if at := slices.IndexFunc(told, func(e codex.Event) bool { return e.Ago() != "" }); at >= 0 {
			last, f.Ago = told[at], told[at].Ago()
		}
	}
	f.Dead, f.DeadEvent = last.Chapter, last.ID
	for _, e := range k.eventsOf(i) {
		if at, ok := k.owner[e.SubjectID]; ok && at == i && e.Chapter > f.Dead && acts(e) {
			f.Acts, f.ActsEvent = e.Chapter, e.ID
			break
		}
	}
	return f
}

// lived reports whether an entity does something or fights before an event.
func (k *known) lived(i int, event codex.Event) bool {
	for _, e := range k.eventsOf(i) {
		if e.ID >= event.ID {
			break
		}
		if at, ok := k.owner[e.SubjectID]; acts(e) && !e.LooksBack() && (e.Type == "combat" || ok && at == i) {
			return true
		}
	}
	return false
}

var (
	// isDead fits a sentence that names a state and not what brings it about.
	isDead = regexp.MustCompile(`\b(is|are|was|were) (already |long )?(dead|deceased)\b`)
	killed = regexp.MustCompile(`\bkill`)
)

// soonAfter is how many chapters after a death one that tells how many years
// ago it was still speaks of a time before the first.
const soonAfter = 100

// before reports whether a death is from before the chapter of the event: the
// chapter looks back at it, or it is of somebody who was not around until then
// and either was dead already or is said to have died years ago.
func (k *known) before(i int, death codex.Event) bool {
	if death.LooksBack() {
		return true
	}
	if k.lived(i, death) {
		return false
	}
	if isDead.MatchString(death.Summary) && !killed.MatchString(death.Summary) {
		return true
	}
	return slices.ContainsFunc(k.eventsOf(i), func(e codex.Event) bool {
		at, ok := k.owner[e.SubjectID]
		if !ok || at != i || !ends(e) || !e.LooksBack() {
			return false
		}
		return e.Chapter <= death.Chapter || e.Chapter <= death.Chapter+soonAfter && !strings.Contains(e.Ago(), "month") && e.Ago() != ""
	})
}

// acts reports whether an event speaks against the death of its subject: they
// fight, gain or lose something, or are in a state or at a level now. The
// chapters go on to name the class, the titles and the friends of the dead.
func acts(e codex.Event) bool {
	if e.Doubtful() || e.Time != "now" || e.Temporary != "" || e.Source == "speech" {
		return false
	}
	switch {
	case e.Type == "combat":
		return true
	case e.Type == "status":
		return !slices.Contains(deadWords, strings.ToLower(e.Label))
	case e.Type == "stat":
		return slices.ContainsFunc(e.Values, func(v novel.Value) bool { return textmatch.Normalize(v.Attribute) == "level" })
	}
	return slices.Contains([]string{"gains", "loses", "completes", "fails"}, e.Change)
}
