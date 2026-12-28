package companion

import (
	"cmp"
	"regexp"
	"slices"
	"strings"

	"overgeared-codex/internal/codex"
	"overgeared-codex/internal/fold"
	"overgeared-codex/internal/novel"
	"overgeared-codex/internal/textmatch"
)

// The labels of a state that say that somebody is dead, and that somebody who
// was dead is around again.
var (
	deadWords  = []string{"dead", "died", "killed", "deceased", "destroyed", "annihilated", "extinguished", "turned to ash", "beheaded", "soul destroyed", "soul annihilated"}
	aliveWords = []string{"alive", "alive again", "revived", "resurrected", "reborn", "respawned", "undead", "death knight", "lich"}
)

// The labels of a state that say that a place, a faction or an item is no more,
// and that it is there again. One that is damaged or sealed is still there.
var (
	goneWords = []string{"destroyed", "annihilated", "disbanded", "dissolved", "perished", "wiped out", "defunct"}
	backWords = []string{"restored", "rebuilt", "re-established", "alive again"}
)

// endingKinds are the kinds of things, besides beings, that can come to an end.
var endingKinds = []string{"place", "faction", "item"}

// fateView is the last word on the death of somebody, or on the end of a thing.
type fateView struct {
	// Word is the label of the end of a thing, such as destroyed, and dead for a
	// being. It is empty if neither has ended.
	Word string
	// Dead is the first chapter that says that they are dead, since something
	// last happened to them, and 0 if they are not dead as of the last word on
	// it. DeadEvent is the event that says so.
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

// Gone reports whether somebody is dead or something at its end, and nothing
// speaks against it.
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

// Title is the word as the start of a sentence.
func (f fateView) Title() string {
	if f.Word == "" {
		return ""
	}
	return strings.ToUpper(f.Word[:1]) + f.Word[1:]
}

// ends reports whether an event says that its subject is dead, as a fact that
// lasts.
func ends(e codex.Event) bool {
	return e.Type == "status" && !e.Doubtful() && e.Time != "hypothetical" && e.Temporary == "" && slices.Contains(deadWords, strings.ToLower(e.Label))
}

// fate returns what became of an entity.
func (k *known) fate(i int) fateView {
	if kind := k.entities[i].Kind; !being(kind) {
		if !slices.Contains(endingKinds, kind) {
			return fateView{}
		}
		return k.end(i)
	}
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
	// Later chapters mention a death again, so the first one that tells of it
	// counts, unless something happens to the dead in between.
	last := told[0]
	for _, e := range k.eventsOf(i) {
		if at, ok := k.owner[e.SubjectID]; !ok || at != i || !acts(e) || e.Chapter <= last.Chapter {
			continue
		}
		if at := slices.IndexFunc(told, func(t codex.Event) bool { return t.ID > e.ID && t.Time == "now" }); at >= 0 {
			last = told[at]
		}
	}
	if f.Before = k.before(i, told[0]); f.Before {
		last = told[0]
		if at := slices.IndexFunc(told, func(e codex.Event) bool { return e.Ago() != "" }); at >= 0 {
			last, f.Ago = told[at], told[at].Ago()
		}
	}
	f.Word, f.Dead, f.DeadEvent = "dead", last.Chapter, last.ID
	said := told[len(told)-1].Chapter // whoever is called dead again after an event has not come back in it
	for _, e := range k.eventsOf(i) {
		if at, ok := k.owner[e.SubjectID]; ok && at == i && e.Chapter > max(said, f.Dead) && acts(e) {
			f.Acts, f.ActsEvent = e.Chapter, e.ID
			break
		}
	}
	return f
}

// end returns what became of a place, a faction or an item. The chapters go on to
// name what is no more, so only a statement that it is there again undoes its
// end, or somebody who gains the item.
func (k *known) end(i int) fateView {
	var f fateView
	back := false
	for _, e := range k.eventsOf(i) {
		if e.Doubtful() || e.Time == "hypothetical" || e.Temporary != "" || e.Source == "speech" {
			continue
		}
		subject, isSubject := k.owner[e.SubjectID]
		if !isSubject || subject != i {
			if e.Type == "item" && e.Change == "gains" && e.Time == "now" && f.Dead > 0 && e.Chapter > f.Dead {
				f, back = fateView{}, true
			}
			continue
		}
		if e.Type != "status" {
			continue
		}
		label := strings.ToLower(e.Label)
		switch {
		case slices.Contains(goneWords, label):
			// A look back at the end of what was there again since says nothing
			// about now.
			if f.Dead > 0 || back && e.Time != "now" {
				continue
			}
			f = fateView{Word: label, Dead: e.Chapter, DeadEvent: e.ID, Before: e.LooksBack(), Ago: e.Ago()}
		case slices.Contains(backWords, label) && e.Time == "now":
			f, back = fateView{}, true
		}
	}
	return f
}

// untilTheEnd marks a tie that ended with the one who had it.
const untilTheEnd = "until the end"

// past moves the ties that hold to those that are over where one side is no
// more: what somebody has or belongs to, and who has an item. The gone no longer
// have their items and quests, unless a chapter after their end says so. They
// keep their class, titles and people, which say who they were.
func (k *known) past(i int, s fold.State) fold.State {
	fates := map[int]fateView{}
	fate := func(i int) fateView {
		f, ok := fates[i]
		if !ok {
			f = k.fate(i)
			fates[i] = f
		}
		return f
	}
	outlived := func(owner int, l fold.Link) bool {
		f := fate(owner)
		return f.Gone() && l.Last <= f.Dead
	}
	s.Has, s.Had = over(s.Has, s.Had, func(kind string, l fold.Link) string {
		if to := l.To.Entity; to >= 0 && !being(k.entities[to].Kind) && (kind == "affiliation" || kind == "item") {
			if word := fate(to).Word; word != "" {
				return word
			}
		}
		if (kind == "item" || kind == "quest") && outlived(i, l) {
			return untilTheEnd
		}
		return ""
	})
	if kind := k.entities[i].Kind; kind == "item" || kind == "quest" {
		s.HeldBy, s.HadBy = over(s.HeldBy, s.HadBy, func(tie string, l fold.Link) string {
			if word := fate(i).Word; word != "" && (tie == "affiliation" || tie == "item") {
				return word
			}
			if tie == kind && l.To.Entity >= 0 && outlived(l.To.Entity, l) {
				return untilTheEnd
			}
			return ""
		})
	}
	return s
}

// over moves the links for which ended has a word from the groups that hold to
// those that do not.
func over(hold, had []fold.Group, ended func(kind string, l fold.Link) string) (still, not []fold.Group) {
	not = slices.Clone(had)
	for _, g := range hold {
		kept := fold.Group{Type: g.Type}
		var moved []fold.Link
		for _, l := range g.Links {
			if word := ended(g.Type, l); word != "" {
				l.Ended = word
				moved = append(moved, l)
			} else {
				kept.Links = append(kept.Links, l)
			}
		}
		if len(kept.Links) > 0 {
			still = append(still, kept)
		}
		if len(moved) == 0 {
			continue
		}
		at := slices.IndexFunc(not, func(o fold.Group) bool { return o.Type == g.Type })
		if at < 0 {
			not = append(not, fold.Group{Type: g.Type, Links: moved})
			continue
		}
		links := append(slices.Clone(not[at].Links), moved...)
		slices.SortStableFunc(links, func(x, y fold.Link) int { return cmp.Compare(y.Last, x.Last) })
		not[at].Links = links
	}
	return still, not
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
// fight, gain something, or are in a state or at a level now. The chapters go on
// to name the class, the titles and the friends of the dead, and tell what they
// lost by dying.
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
	return slices.Contains([]string{"gains", "completes"}, e.Change)
}
