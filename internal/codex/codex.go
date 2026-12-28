// Package codex holds what is known about a novel, numbered so that pages can
// lead to every statement.
package codex

import (
	"cmp"
	"slices"

	"overgeared-codex/internal/names"
	"overgeared-codex/internal/novel"
	"overgeared-codex/internal/textmatch"
)

// The number of an entity or event is its place in the result of its chapter,
// counted from 1, plus perChapter for each chapter. What a person added is
// counted on its own, from firstAdded on. A number therefore stays the same
// when other chapters are extracted, or when this one is corrected.
const (
	perChapter = 10_000
	firstAdded = 5_000
)

// Chapter returns the chapter of the entity or event with the number id.
func Chapter(id int64) int { return int(id / perChapter) }

// EventIDs and EntityIDs return the numbers of the events and entities of a
// result, in its order.
func EventIDs(x novel.Extraction) []int64 {
	return ids(x.Chapter, x.Events, func(e novel.CheckedEvent) bool { return e.Added })
}

func EntityIDs(x novel.Extraction) []int64 {
	return ids(x.Chapter, x.Entities, func(e novel.CheckedEntity) bool { return e.Added })
}

func ids[T any](chapter int, all []T, added func(T) bool) []int64 {
	numbers := make([]int64, len(all))
	extracted, more := 1, firstAdded
	for i, item := range all {
		next := &extracted
		if added(item) {
			next = &more
		}
		numbers[i] = int64(chapter)*perChapter + int64(*next)
		*next++
	}
	return numbers
}

// Event is one fact that a chapter states.
type Event struct {
	ID      int64 `json:"id"`
	Chapter int   `json:"chapter"`
	novel.Event
	// SubjectID and ObjectID are the listed entities behind the names, or 0
	// if the chapter does not list the name. OwnerID is the one behind the
	// owner of the version of a skill, and SpeakerID the one who makes a claim.
	SubjectID int64    `json:"subject_id,omitempty"`
	ObjectID  int64    `json:"object_id,omitempty"`
	OwnerID   int64    `json:"owner_id,omitempty"`
	SpeakerID int64    `json:"speaker_id,omitempty"`
	Problems  []string `json:"problems,omitempty"`
	// Corrected is true if a person changed or added it.
	Corrected bool `json:"corrected,omitempty"`
}

// Doubtful reports whether a check puts the fact itself in doubt.
func (e Event) Doubtful() bool { return novel.Doubtful(e.Problems) }

// Listed is an entity as a chapter lists it, with what the checks found.
type Listed struct {
	ID      int64 `json:"id"`
	Chapter int   `json:"chapter"`
	novel.Entity
	Problems  []string `json:"problems,omitempty"`
	Corrected bool     `json:"corrected,omitempty"`
	// Is is the name of the entity that a person says this is, whatever the
	// chapter calls it, and IsKind its kind. They are empty if nobody did.
	Is     string `json:"is,omitempty"`
	IsKind string `json:"is_kind,omitempty"`
}

// namesakes are the entities of a chapter by their normalized name. A quest
// can have the name of the skill that it leads to.
type namesakes map[string][]Listed

// find returns the ID of the entity that a name in an event means, or 0 if
// there is none: the first one of the kinds, and otherwise the first one.
func (n namesakes) find(name string, kinds ...string) int64 {
	all := n[textmatch.Normalize(name)]
	for _, l := range all {
		if slices.Contains(kinds, l.Kind) {
			return l.ID
		}
	}
	if len(all) == 0 {
		return 0
	}
	return all[0].ID
}

// beings are the kinds that have, do and say things.
var beings = []string{"character", "monster", "faction"}

// objects returns the kinds that the object of an event of a type can have.
func objects(kind string) []string {
	if kind == "affiliation" || kind == "combat" {
		return beings
	}
	return []string{kind}
}

// Number returns the entities and events of a chapter with their numbers. What
// a person took out is left out, and its number stays unused.
func Number(x novel.Extraction) ([]Listed, []Event) {
	entityIDs, eventIDs := EntityIDs(x), EventIDs(x)
	var listed []Listed
	at := namesakes{}
	for i, e := range x.Entities {
		if e.Dropped {
			continue
		}
		l := Listed{ID: entityIDs[i], Chapter: x.Chapter, Entity: e.Entity, Problems: e.Problems, Corrected: e.Corrected, Is: e.Is, IsKind: e.IsKind}
		// An alias that the chapter does not hold is an invention.
		l.Aliases = slices.DeleteFunc(slices.Clone(e.Aliases), func(alias string) bool {
			return slices.Contains(e.Problems, novel.AliasProblem(alias))
		})
		listed = append(listed, l)
		key := textmatch.Normalize(e.Name)
		at[key] = append(at[key], l)
	}

	var events []Event
	for i, e := range x.Events {
		if e.Dropped {
			continue
		}
		ev := Event{ID: eventIDs[i], Chapter: x.Chapter, Event: e.Event, Problems: e.Problems, Corrected: e.Corrected}
		// An event can spell a name with other quotes than the list.
		if e.Object == "" {
			// An event without an object is about a thing of its own type.
			ev.SubjectID = at.find(e.Subject, e.Type)
		} else {
			ev.SubjectID, ev.ObjectID = at.find(e.Subject, beings...), at.find(e.Object, objects(e.Type)...)
		}
		ev.OwnerID, ev.SpeakerID = at.find(e.Owner, beings...), at.find(e.Speaker, beings...)
		if slices.Contains(e.Problems, novel.QuotedProblem) {
			ev.Source = "speech"
		}
		events = append(events, ev)
	}
	return listed, events
}

// Codex is what the chapters say and what was decided about the names in them.
// Its entities and events are in the order of the chapters.
type Codex struct {
	Listed    []Listed
	Events    []Event
	Decisions []names.Decision
	// Narrators are who tells the chapters that do not name their narrator.
	Narrators map[int]names.Name
	// Kinds are the kinds of entities that the chapters file differently.
	Kinds []names.Filing
	// Sortings are the sorts, races and factions that were decided.
	Sortings []names.Sorting
}

// Upto returns the part of c that a reader of chapter upto can know. The
// decisions stay, because each says from which chapter on it counts.
func (c *Codex) Upto(upto int) *Codex {
	part := *c
	n, _ := slices.BinarySearchFunc(c.Listed, upto+1, func(l Listed, n int) int { return cmp.Compare(l.Chapter, n) })
	part.Listed = c.Listed[:n:n]
	n, _ = slices.BinarySearchFunc(c.Events, upto+1, func(e Event, n int) int { return cmp.Compare(e.Chapter, n) })
	part.Events = c.Events[:n:n]
	return &part
}

// tieTypes are the types of events whose object tells who the subject is.
var tieTypes = []string{"class", "title", "skill", "item"}

// Mentions returns the entities as the chapters list them, with what the
// events say about each. An entity whose name its chapter does not hold is
// left out.
func (c *Codex) Mentions() []names.Mention {
	var mentions []names.Mention
	at := map[int64]int{}
	for _, l := range c.Listed {
		if slices.Contains(l.Problems, novel.NameProblem) {
			continue
		}
		at[l.ID] = len(mentions)
		m := names.Mention{ID: l.ID, Chapter: l.Chapter, Name: l.Name, Named: l.Named, Kind: l.Kind, Description: l.Description, Aliases: l.Aliases}
		if l.Is != "" {
			m.Name, m.Named, m.Kind = l.Is, true, cmp.Or(l.IsKind, l.Kind)
		}
		mentions = append(mentions, m)
	}
	for _, e := range c.Events {
		if e.Doubtful() {
			continue
		}
		i, hasSubject := at[e.SubjectID]
		j, hasObject := at[e.ObjectID]
		if e.Evidence != "" {
			if hasSubject {
				mentions[i].Quotes = append(mentions[i].Quotes, e.Evidence)
			}
			if hasObject && !(hasSubject && i == j) {
				mentions[j].Quotes = append(mentions[j].Quotes, e.Evidence)
			}
		}
		// What somebody has for a while does not tell who they are.
		if hasSubject && hasObject && mentions[j].Named && e.Temporary == "" && slices.Contains(tieTypes, e.Type) {
			mentions[i].Has = append(mentions[i].Has, names.Of(mentions[j].Name, mentions[j].Kind))
		}
	}
	return mentions
}

// Book returns the names in c with what was decided about them.
func (c *Codex) Book() *names.Book {
	b := names.NewBook(c.Mentions(), c.Decisions, c.Narrators)
	b.File(c.Kinds)
	b.Sort(c.Sortings)
	return b
}
