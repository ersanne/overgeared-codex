// Package fold works out what is known about an entity from the events of
// the chapters a reader has read.
//
// It selects statements and never invents one: every value it shows stands
// in an event, and names the chapter it comes from.
package fold

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"

	"overgeared-codex/internal/codex"
	"overgeared-codex/internal/novel"
	"overgeared-codex/internal/textmatch"
)

// Ref is an entity that an event names.
type Ref struct {
	// Entity is its number among the entities, or -1 if it is none of them.
	Entity int
	// Name is the name as the latest event writes it.
	Name string
}

// State is what the events say about one entity.
type State struct {
	// Stats are the attributes with a stated value, the most often stated
	// first.
	Stats []Stat
	// Loose are attributes of which only changes are known.
	Loose []Stat
	// Has are the links to what the entity has. Had are those that have ended,
	// and those of which the chapters only tell as something from before. A
	// look back does not say that a link has ended, so it ends none.
	Has []Group
	Had []Group
	// HeldBy and HadBy are the links that others have to the entity.
	HeldBy []Group
	HadBy  []Group
	// Does are the events that say what an item or a skill does, the latest
	// first.
	Does []codex.Event
	// Status are the lasting changes of state, the latest first.
	Status []codex.Event
	// Passing are the facts that hold only during a passing state, the
	// latest first.
	Passing []codex.Event
	// Flagged counts the events that were left out because a check puts them
	// in doubt.
	Flagged int
}

// Stat is an attribute of an entity.
type Stat struct {
	Attribute string
	// About is the other entity that the value concerns, such as the person
	// an affinity is with. Its name is empty if there is none.
	About Ref
	// Owner is whose version of a skill the value describes. Its name is empty
	// if the value holds for everyone who has the skill, or the chapter does
	// not say whose version it means.
	Owner Ref
	// Value is the value that was stated last. The narrator and the game
	// system are believed over what a character says, and an exact value
	// over a vague one, such as "over 70".
	Value Statement
	// Also are statements that disagree with Value: other values from the
	// same chapter, and later ones that are vague or a character's claim.
	Also []Statement
	// Changes are the amounts stated after Value. See Sum.
	Changes []Statement
	// History holds every statement about the attribute, in order.
	History []Statement
}

// Statement is one value as an event gives it.
type Statement struct {
	Event   int64
	Chapter int
	Value   string
	// Change is true for an amount that is added or taken away. Of these,
	// Lasting is true if the entity itself is different from then on, and
	// Effect if the entity gives the amount or gets it from something else.
	// Both are false if the event does not tell.
	Change  bool
	Lasting bool
	Effect  bool
	Source  string
}

// Claim reports whether a character says it.
func (s Statement) Claim() bool { return s.Source == "speech" }

var vague = regexp.MustCompile(`(?i)\b(about|above|almost|approximately|around|at least|at most|below|close to|fewer than|high|higher than|less than|low|lower than|more than|nearly|over|roughly|under|up to)\b`)

// standing says how far a statement can be relied on. One with a lower
// standing never replaces one with a higher.
func (s Statement) standing() int {
	switch {
	case s.Claim():
		return 0
	case vague.MatchString(s.Value):
		return 1
	}
	return 2
}

// Group holds the links of one type.
type Group struct {
	Type  string
	Links []Link
}

// Link ties the entity to another one.
type Link struct {
	To Ref
	// First and Last are the first and last chapters that state the link,
	// and Count is the number of events that do. Looks back count only if
	// there is nothing else.
	First int
	Last  int
	Count int
	// Latest is the event that states it last. Only its summary tells
	// whether an item was obtained, used or lost.
	Latest codex.Event
	// Claim is true if only characters say it, and neither the narrator nor
	// the game system does.
	Claim bool
	// Ended says how the link ended, as the change of its latest event has it,
	// or is empty if it has not.
	Ended string
	// Label is what the latest event that says so calls the subject.
	Label string
}

// noState are the types of events whose values measure a moment and not the
// entity.
var noState = []string{"combat", "comparison"}

// Of returns the state of an entity after the events, which are in the order
// of the novel. The entities map the ID of a mention to the number of its
// entity.
func Of(entity int, events []codex.Event, entities map[int64]int) State {
	ref := func(id int64, name string) Ref {
		if i, ok := entities[id]; ok {
			return Ref{i, name}
		}
		return Ref{-1, name}
	}
	var (
		s     State
		stats = newOrdered[Stat]()
		links = newOrdered[link]()
		held  = newOrdered[link]()
	)
	for _, e := range events {
		subject, object := ref(e.SubjectID, e.Subject), ref(e.ObjectID, e.Object)
		isSubject, isObject := subject.Entity == entity, object.Entity == entity
		if !isSubject && !isObject {
			continue
		}
		if e.Doubtful() {
			s.Flagged++
			continue
		}
		if e.Time == "hypothetical" {
			continue
		}
		if e.Temporary != "" {
			if isSubject {
				s.Passing = append(s.Passing, e)
			}
			continue
		}
		linking := e.Object != "" && slices.Contains(novel.LinkTypes, e.Type)
		if isObject && !isSubject {
			if linking {
				held.get(key(e.Type, subject)).state(e, subject)
			}
			continue
		}
		if linking {
			links.get(key(e.Type, object)).state(e, object)
			continue
		}
		if e.Time != "now" {
			continue
		}
		if e.Type == "status" {
			s.Status = append(s.Status, e)
		}
		if e.Object == "" && (e.Type == "item" || e.Type == "skill") {
			s.Does = append(s.Does, e)
		}
		if slices.Contains(noState, e.Type) {
			continue
		}
		owner := ref(e.OwnerID, e.Owner)
		for _, v := range e.Values {
			v = spelled(v)
			stat := stats.get(textmatch.Normalize(v.Attribute) + "\n" + key("", object) + "\n" + key("", owner))
			stat.Attribute, stat.About, stat.Owner = v.Attribute, object, owner
			stat.History = append(stat.History, Statement{Event: e.ID, Chapter: e.Chapter, Value: v.Value,
				Change: v.Amount(), Lasting: v.Kind == novel.Change, Effect: v.Kind == novel.Effect, Source: e.Source})
		}
	}

	for _, stat := range stats.all {
		if stat.settle() {
			s.Stats = append(s.Stats, *stat)
		} else {
			s.Loose = append(s.Loose, *stat)
		}
	}
	slices.SortStableFunc(s.Stats, func(x, y Stat) int { return cmp.Compare(len(y.History), len(x.History)) })
	holds := func(l *link) bool { return l.Latest.Time == "now" && l.Ended == "" }
	over := func(l *link) bool { return !holds(l) }
	s.Has, s.Had = groups(links.all, holds), groups(links.all, over)
	s.HeldBy, s.HadBy = groups(held.all, holds), groups(held.all, over)
	slices.Reverse(s.Status)
	slices.Reverse(s.Does)
	slices.Reverse(s.Passing)
	return s
}

// settle picks the value from the history. It reports false if the history
// holds only changes.
func (s *Stat) settle() bool {
	at := s.pick(func(st Statement) bool { return !st.Change })
	if at < 0 {
		// What an item gives to an attribute is a value of the item.
		at = s.pick(func(st Statement) bool { return st.Effect })
	}
	if at < 0 {
		s.Changes = s.History
		return false
	}
	s.Value = s.History[at]
	said := map[string]bool{textmatch.Normalize(s.Value.Value): true}
	for i, st := range s.History {
		switch {
		case st.Change:
			// A change in the event that gives the value is the step that led
			// to it. What an item gives does not change the entity.
			if i > at && st.Event != s.Value.Event && !st.Effect {
				s.Changes = append(s.Changes, st)
			}
		case st.Chapter >= s.Value.Chapter && !said[textmatch.Normalize(st.Value)]:
			said[textmatch.Normalize(st.Value)] = true
			s.Also = append(s.Also, st)
		}
	}
	return true
}

// pick returns the place of the statement to rely on among those that fit, or
// -1 if none does.
func (s *Stat) pick(fits func(Statement) bool) int {
	at := -1
	for i, st := range s.History {
		if fits(st) && (at < 0 || st.standing() >= s.History[at].standing()) {
			at = i
		}
	}
	return at
}

// resets are the attributes that start over, so that adding up what is gained
// gives no number that means anything.
var resets = []string{"experience"}

// Sum returns the value with the changes since, and false if they do not add
// up to one: if the value or a change is no plain whole number stated as fact,
// or if a change does not say that it lasts.
func (s Stat) Sum() (int, bool) {
	sum, ok := s.Value.Exact()
	if !ok || len(s.Changes) == 0 || slices.Contains(resets, textmatch.Normalize(s.Attribute)) {
		return 0, false
	}
	for _, change := range s.Changes {
		n, ok := change.amount()
		if !ok {
			return 0, false
		}
		sum += n
	}
	return sum, true
}

// ends are the changes that end a link.
var ends = []string{"loses", "completes", "fails"}

// Ends reports whether the event ends the link that it states.
func Ends(e codex.Event) bool { return slices.Contains(ends, e.Change) }

// Total returns the sum in words, or nothing if there is none.
func (s Stat) Total() string {
	if sum, ok := s.Sum(); ok {
		return Thousands(sum)
	}
	return ""
}

// Thousands writes a number with a comma between its thousands, as the chapters
// do.
func Thousands(n int) string {
	sign := ""
	if n < 0 {
		sign, n = "-", -n
	}
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return sign + s
}

type link struct {
	kind string
	Link
}

// state adds an event that states the link.
func (l *link) state(e codex.Event, to Ref) {
	if l.Latest.Time == "now" && e.Time != "now" {
		return
	}
	if l.Count == 0 || l.Latest.Time != "now" && e.Time == "now" {
		*l = link{kind: e.Type, Link: Link{First: e.Chapter, Claim: true}}
	}
	l.To, l.Last, l.Latest, l.Ended = to, e.Chapter, e, ""
	if Ends(e) {
		l.Ended = e.Change
	}
	if e.Label != "" {
		l.Label = e.Label
	}
	l.Claim = l.Claim && e.Source == "speech"
	l.Count++
}

// groups sorts the links that keep accepts by type, the latest first.
func groups(links []*link, keep func(*link) bool) []Group {
	var all []Group
	for _, kind := range novel.LinkTypes {
		g := Group{Type: kind}
		for _, l := range links {
			if l.kind == kind && keep(l) {
				g.Links = append(g.Links, l.Link)
			}
		}
		slices.SortStableFunc(g.Links, func(x, y Link) int {
			return cmp.Or(cmp.Compare(y.Last, x.Last), cmp.Compare(y.Count, x.Count))
		})
		if len(g.Links) > 0 {
			all = append(all, g)
		}
	}
	return all
}

// key identifies what an event links to: the entity, or the name if it is
// none of the entities.
func key(kind string, r Ref) string {
	if r.Entity >= 0 {
		return kind + "\n#" + strconv.Itoa(r.Entity)
	}
	return kind + "\n" + textmatch.Normalize(r.Name)
}

// ordered is a map that remembers the order in which keys were added.
type ordered[T any] struct {
	at  map[string]*T
	all []*T
}

func newOrdered[T any]() *ordered[T] { return &ordered[T]{at: map[string]*T{}} }

// get returns what is stored under key, which is empty at first.
func (o *ordered[T]) get(key string) *T {
	v, ok := o.at[key]
	if !ok {
		v = new(T)
		o.at[key] = v
		o.all = append(o.all, v)
	}
	return v
}
