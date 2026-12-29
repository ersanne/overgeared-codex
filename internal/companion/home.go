package companion

import (
	"cmp"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"overgeared-codex/internal/codex"
	"overgeared-codex/internal/fold"
	"overgeared-codex/internal/novel"
	"overgeared-codex/internal/textmatch"
)

const (
	// recentChapters is how many chapters, ending with the one shown, count as
	// recent for what changed.
	recentChapters = 8
	// homeChanges, maxCast and maxWorld bound the lists of the landing page, and
	// chapterChanges that of the page of a chapter.
	homeChanges    = 6
	chapterChanges = 8
	maxCast        = 6
	maxWorld       = 3
	// maxAround and maxFights bound the lists of who else is around and of the
	// latest fights.
	maxAround = 4
	maxFights = 3
)

// newName is the kind of change for an entity that appears first.
const newName = "new name"

// homeView is the landing page at a chapter.
type homeView struct {
	// From is the first of the recent chapters.
	From    int
	Changed []changeView
	Cast    []castView
	World   []worldGroup
	// Realm is a small map of the factions, or nil.
	Realm *realmView
	// Around are the characters outside the cast that the last chapters name
	// most, and Lately is the first of those chapters.
	Around []aroundView
	Lately int
	// Fights are the latest ones, the last first.
	Fights []foughtView
}

// foughtView is a fight, and how often the same two fought with the same end
// since the chapter From.
type foughtView struct {
	entryView
	Times, From int
}

// fought returns the latest fights, those between the same two with the same
// end as one.
func fought(entries []entryView) []foughtView {
	var all []foughtView
	for _, e := range slices.Backward(entries) {
		if e.Fight == nil || e.Past {
			continue
		}
		at := slices.IndexFunc(all, func(f foughtView) bool { return *f.Fight == *e.Fight })
		switch {
		case at >= 0:
			all[at].Times++
			all[at].From = e.Chapter
		case len(all) == maxFights:
			return all
		default:
			all = append(all, foughtView{e, 1, e.Chapter})
		}
	}
	return all
}

// aroundView is a character who is around, with the number of the last
// chapters that name them.
type aroundView struct {
	rowView
	Presence presenceView
	Recent   int
}

// changeView is one thing that changed in the recent chapters: an entity that
// appears first, a level that differs from the one before, a link that begins
// or ends, or a lasting change of state.
type changeView struct {
	Chapter int
	// Kind is the type of the event, or "new name".
	Kind    string
	Subject refView
	Object  refView
	// Of is the kind of thing a new name is.
	Of string
	// Summary is that of the event, or what the first chapter says about a new
	// name. It is empty if the source has no sentences.
	Summary string
	// Said is the sentence of an event.
	Said   []segment
	Values []novel.Value
	// Event is the ID of the event, or 0 for a new name.
	Event int64
	// Claim is true if a character says it.
	Claim bool
}

// Unnamed reports whether the sentence leaves out who it is about.
func (c changeView) Unnamed() bool {
	return c.Summary != "" && !strings.Contains(c.Summary, c.Subject.Text)
}

// Unsaid returns the values that the sentence does not say.
func (c changeView) Unsaid() []novel.Value {
	if c.Summary == "" {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(c.Values), func(v novel.Value) bool { return strings.Contains(c.Summary, v.Value) })
}

type castView struct {
	rowView
	// Class is the class stated last, with an empty Text if none is stated.
	Class      refView
	ClassClaim bool
	// Level is nil if no level was ever stated.
	Level *fold.Stat
	// Exact is the level as a number, if HasExact.
	Exact    int
	HasExact bool
	// Presence shows in which chapters they appear.
	Presence presenceView
}

// worldGroup is a kind of thing, with the names that the most chapters
// mention, as the way to the page that lists it.
type worldGroup struct {
	Kind    string
	Names   []string
	Address string
	// More is how many entities of the kind are not among the names.
	More int
}

// worldKinds is the order of the groups of the landing page.
var worldKinds = []string{"faction", "place", "quest", "item", "skill", "title", "class", "monster"}

// changeTypes are the types of events that change something whatever their
// values.
var changeTypes = []string{"class", "title", "skill", "item", "quest", "affiliation", "status"}

func (s *Server) home(v *view, r *http.Request) error {
	rows := v.rows()
	h := &homeView{From: max(1, v.Upto-recentChapters+1)}
	h.Changed = v.changed(h.From, v.Upto, homeChanges)
	h.Cast = v.cast(rows)
	h.Lately = max(1, v.Upto-lately+1)
	h.Around = v.around(rows, h.Cast)
	h.Fights = fought(v.entries())
	for _, kind := range worldKinds {
		g := worldGroup{Kind: kind, Address: withQuery(pageAt(v.Upto, "/entities"), url.Values{"kind": {kind}})}
		switch kind {
		case "faction":
			g.Address = pageAt(v.Upto, "/factions")
		case "place":
			g.Address = pageAt(v.Upto, "/places")
		case "item":
			g.Address = pageAt(v.Upto, "/armory")
		}
		for _, row := range rows {
			switch {
			case row.Entity.Kind != kind:
			case len(g.Names) == maxWorld:
				g.More++
			default:
				g.Names = append(g.Names, row.Entity.Name)
			}
		}
		if len(g.Names) > 0 {
			h.World = append(h.World, g)
		}
	}
	h.Realm = v.realm(true)
	v.Home = h
	return nil
}

// changed returns what changed in the chapters from one to another, the latest
// first. If that is more than most, what concerns the most mentioned entities
// is kept, and of one entity a third at most while there are others.
func (v *view) changed(from, to, most int) []changeView {
	type weighed struct {
		changeView
		chapters int
	}
	var all []weighed
	ties := v.turns()
	// levels holds the events that state a new level of an entity, once one of
	// its levels is looked at, and entered the chapters that have an entry for
	// it, or for the version of one owner if it is a skill.
	type levelled struct {
		entity, chapter int
		owner           string
	}
	levels := map[int]map[int64]bool{}
	entered := map[levelled]bool{}
	for _, e := range v.events {
		if e.Chapter < from || e.Chapter > to || e.Doubtful() || e.Time != "now" || e.Temporary != "" {
			continue
		}
		subject, ok := v.owner[e.SubjectID]
		if !ok || !slices.Contains(changeTypes, e.Type) && !statesLevel(e) {
			continue
		}
		switch {
		case e.Type == "stat":
			if levels[subject] == nil {
				levels[subject] = v.newLevels(subject)
			}
			at := levelled{subject, e.Chapter, textmatch.Normalize(e.Owner)}
			if !levels[subject][e.ID] || entered[at] {
				continue
			}
			entered[at] = true
		case slices.Contains(novel.LinkTypes, e.Type) && e.Object != "" && !ties[e.ID]:
			continue
		case e.LooksBack(), ends(e) && v.before(subject, e):
			// It is told now, and changed long ago.
			continue
		}
		ev := v.event(e)
		all = append(all, weighed{changeView{Chapter: e.Chapter, Kind: e.Type, Subject: ev.SubjectRef, Object: ev.ObjectRef,
			Summary: e.Summary, Said: said(e, ev.SubjectRef, ev.ObjectRef), Values: e.Values, Event: e.ID, Claim: e.Source == "speech"}, v.entities[subject].Chapters})
	}
	descriptions := map[int64]string{}
	for _, l := range v.listed {
		descriptions[l.ID] = l.Description
	}
	for _, e := range v.entities {
		if e.First < from || e.First > to || isNarrator(e) {
			continue
		}
		all = append(all, weighed{changeView{Chapter: e.First, Kind: newName, Of: e.Kind, Subject: refView{Text: e.Name, ID: e.Mentions[0]},
			Summary: descriptions[e.Mentions[0]]}, e.Chapters})
	}
	latestFirst := func(x, y weighed) int {
		return cmp.Or(cmp.Compare(y.Chapter, x.Chapter), cmp.Compare(y.Event, x.Event))
	}
	slices.SortStableFunc(all, func(x, y weighed) int {
		return cmp.Or(cmp.Compare(y.chapters, x.chapters), latestFirst(x, y))
	})
	if len(all) > most {
		// Whoever changes most leaves room for the others.
		var first, rest []weighed
		of := map[int64]int{}
		for _, w := range all {
			if of[w.Subject.ID]++; w.Subject.ID != 0 && of[w.Subject.ID] > most/3 {
				rest = append(rest, w)
			} else {
				first = append(first, w)
			}
		}
		all = append(first, rest...)[:most]
	}
	slices.SortStableFunc(all, latestFirst)
	var changes []changeView
	for _, w := range all {
		changes = append(changes, w.changeView)
	}
	return changes
}

// turns returns the IDs of the events with which a link begins, ends or begins
// again. A link is the type, the entity that is the subject and the object, which counts
// as its entity and, if it is none, as its name. A look back and a claim state
// a link too. Flagged, hypothetical and passing events state none.
func (v *view) turns() map[int64]bool {
	type tie struct {
		kind            string
		subject, object int
		// name is that of an object that is no entity, whose number is -1.
		name string
	}
	// ended says of every link that was stated whether it is over.
	ended := map[tie]bool{}
	turns := map[int64]bool{}
	for _, e := range v.events {
		subject, ok := v.owner[e.SubjectID]
		if !ok || !slices.Contains(novel.LinkTypes, e.Type) || e.Object == "" ||
			e.Doubtful() || e.Time == "hypothetical" || e.Temporary != "" {
			continue
		}
		t := tie{kind: e.Type, subject: subject, object: -1}
		if object, ok := v.owner[e.ObjectID]; ok {
			t.object = object
		} else {
			t.name = textmatch.Normalize(e.Object)
		}
		ends := fold.Ends(e)
		if was, stated := ended[t]; !stated || was != ends && e.Time == "now" {
			ended[t], turns[e.ID] = ends, true
		}
	}
	return turns
}

// newLevels returns the IDs of the events that state a new exact level of the
// entity: in a chapter whose last exact level differs from the one stated last
// in the chapters before, those that state that last level.
func (v *view) newLevels(i int) map[int64]bool {
	ids := map[int64]bool{}
	for _, level := range v.state(i).AllLevels() {
		points := level.Points()
		changed := map[int]int{} // the new level of a chapter
		for n, p := range points {
			if n == 0 || points[n-1].Level != p.Level {
				changed[p.Chapter] = p.Level
			}
		}
		for _, st := range level.History {
			n, exact := st.Exact()
			if to, ok := changed[st.Chapter]; ok && exact && n == to {
				ids[st.Event] = true
			}
		}
	}
	return ids
}

// statesLevel reports whether the event states an exact level of its subject.
func statesLevel(e codex.Event) bool {
	return e.Type == "stat" && e.Object == "" && slices.ContainsFunc(e.Values, func(value novel.Value) bool {
		_, ok := fold.Statement{Value: value.Value, Change: value.Amount(), Source: e.Source}.Exact()
		return ok && textmatch.Normalize(value.Attribute) == "level"
	})
}

// cast returns the characters that the most chapters mention.
func (v *view) cast(rows []rowView) []castView {
	var cast []castView
	for i, row := range rows {
		if len(cast) == maxCast {
			break
		}
		if row.Entity.Kind != "character" || isNarrator(row.Entity) {
			continue
		}
		state := v.state(i)
		c := castView{rowView: row, Level: state.Level()}
		if l, ok := latest(state.Has, "class"); ok {
			c.Class, c.ClassClaim = v.Link(l.To), l.Claim
		}
		if c.Level != nil {
			c.Exact, c.HasExact = c.Level.Value.Exact()
		}
		c.Presence = v.presence(i)
		cast = append(cast, c)
	}
	return cast
}

// recent returns how many of the last chapters name an entity.
func (v *view) recent(i int) int {
	n, last := 0, 0
	for _, id := range slices.Backward(v.entities[i].Mentions) {
		chapter := codex.Chapter(id)
		if chapter <= v.Upto-lately {
			break
		}
		if chapter != last {
			n, last = n+1, chapter
		}
	}
	return n
}

// around returns the characters that the last chapters name most and that the
// cast does not hold.
func (v *view) around(rows []rowView, cast []castView) []aroundView {
	var all []aroundView
	for i, row := range rows {
		if row.Entity.Kind != "character" || isNarrator(row.Entity) || slices.ContainsFunc(cast, func(c castView) bool { return c.ID == row.ID }) {
			continue
		}
		if n := v.recent(i); n > 1 {
			all = append(all, aroundView{rowView: row, Recent: n})
		}
	}
	slices.SortStableFunc(all, func(x, y aroundView) int { return cmp.Compare(y.Recent, x.Recent) })
	all = all[:min(len(all), maxAround)]
	for n := range all {
		all[n].Presence = v.presence(v.owner[all[n].ID])
	}
	return all
}

// latest returns the link of the given type that was stated last.
func latest(groups []fold.Group, kind string) (fold.Link, bool) {
	for _, g := range groups {
		if g.Type == kind {
			return slices.MaxFunc(g.Links, func(x, y fold.Link) int {
				return cmp.Or(cmp.Compare(x.Latest.Chapter, y.Latest.Chapter), cmp.Compare(x.Latest.ID, y.Latest.ID))
			}), true
		}
	}
	return fold.Link{}, false
}
