package companion

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"overgeared-codex/internal/codex"
	"overgeared-codex/internal/corrections"
	"overgeared-codex/internal/names"
	"overgeared-codex/internal/novel"
	"overgeared-codex/internal/textmatch"
)

// Editor stores what a person corrects.
type Editor interface {
	// Event and Entity return what a chapter says, as it is, with the note of
	// its correction.
	Event(id int64) (novel.CheckedEvent, string, error)
	Entity(id int64) (novel.CheckedEntity, string, error)
	// The methods that correct take nil for what should not be there.
	CorrectEvent(ctx context.Context, id int64, now *novel.Event, note string) error
	CorrectEntity(ctx context.Context, id int64, now *novel.Entity, is, isKind, note string) error
	AddEvent(ctx context.Context, chapter int, now novel.Event, note string) error
	AddEntity(ctx context.Context, chapter int, now novel.Entity, note string) error
	Corrections(upto int) ([]corrections.Correction, error)
	Undo(ctx context.Context, chapter int, of string, number int) error

	Decide(ctx context.Context, decisions ...names.Decision) error
	Forget(ctx context.Context, pair names.Pair) error
	SetNarrator(ctx context.Context, id names.Name, chapters []int) error

	// Link and Unlink store and take back what a place or a faction lies in or
	// belongs to from a chapter on.
	Link(ctx context.Context, s names.Sorting) error
	Unlink(ctx context.Context, s names.Sorting) error
}

// editRoutes adds the pages on which a person corrects what the chapters say.
// They keep to the bookmark like the others.
func (s *Server) editRoutes(mux *http.ServeMux) {
	for path, page := range map[string]http.HandlerFunc{
		"/{upto}/edit/event":    s.page("edit-event.html", s.editEvent),
		"/{upto}/edit/entity":   s.page("edit-entity.html", s.editEntity),
		"/{upto}/edit/names":    s.page("edit-names.html", s.editNames),
		"/{upto}/edit/links":    s.page("edit-links.html", s.editLinks),
		"/{upto}/edit/narrator": s.page("edit-narrator.html", s.editNarrator),
		"/{upto}/corrections":   s.page("corrections.html", s.corrections),
	} {
		mux.HandleFunc("GET "+path, page)
		mux.HandleFunc("POST "+path, func(w http.ResponseWriter, r *http.Request) {
			if !own(r) {
				http.Error(w, "corrections are only made on these pages", http.StatusForbidden)
				return
			}
			page(w, r)
		})
	}
}

// editView is what a form of the edit mode shows.
type editView struct {
	// ID is the number of the entity or event, or 0 for a new one, and
	// Chapter its chapter.
	ID      int64
	Chapter int
	// Error says why the form was not stored.
	Error string
	Note  string
	// Corrected is true if there is a correction already.
	Corrected bool

	Event  novel.CheckedEvent
	Entity novel.CheckedEntity
	// Names are what the chapter lists, and All the entities of the novel.
	Names []string
	All   []nameChoice

	// Own are the names of one entity that a decision can be about, and
	// Decided what was decided about them.
	Own     []nameChoice
	Decided []decisionView
	Links   []linkView
	Target  refView
	Typed   string

	Corrections []corrections.Correction
}

type nameChoice struct {
	Text, Kind string
}

// linkView is a statement about what an entity lies in or belongs to.
type linkView struct {
	Says  string
	Outer refView
	From  int
	By    string
	// Key is the statement as a form sends it.
	Key string
}

// linkWords say what a statement about a link means, by its field and whether
// it is over.
var linkWords = map[string]map[bool]string{
	names.AsIn:   {false: "lies in", true: "lies no more in"},
	names.AsPart: {false: "belongs to", true: "belongs no more to"},
}

type decisionView struct {
	A, B    nameChoice
	Verdict names.Verdict
	From    int
	// By says who decided, and Reason why, unless that draws on chapters
	// after the one shown.
	By, Reason string
	// Pair is the pair as a form sends it.
	Pair string
}

// Rows are the values of the event with room for more.
func (e *editView) Rows() []novel.Value {
	return append(slices.Clip(e.Event.Values), make([]novel.Value, 3)...)
}

// Choices are what the fields of the forms offer.
func (e *editView) Types() []string      { return novel.EventTypes }
func (e *editView) Kinds() []string      { return novel.EntityKinds }
func (e *editView) Changes() []string    { return novel.Changes }
func (e *editView) Sources() []string    { return novel.Sources }
func (e *editView) Times() []string      { return novel.Times }
func (e *editView) ValueKinds() []string { return novel.ValueKinds }

// Aliases are those of the entity, one a line.
func (e *editView) Aliases() string { return strings.Join(e.Entity.Aliases, "\n") }

// started returns the view of a form about the entity or event that the
// address names, or about a new one of a chapter.
func (v *view) started(r *http.Request) (*editView, error) {
	e := &editView{}
	if value := r.URL.Query().Get("id"); value != "" {
		id, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return nil, errUnknown
		}
		e.ID, e.Chapter = id, codex.Chapter(id)
	} else {
		n, err := chapterNumber(r.URL.Query().Get("chapter"))
		if err != nil {
			return nil, errUnknown
		}
		e.Chapter = n
	}
	if e.Chapter > v.Upto {
		return nil, errUnknown
	}
	for _, l := range v.listed {
		if l.Chapter == e.Chapter {
			e.Names = append(e.Names, l.Name)
		}
	}
	for _, entity := range v.entities {
		e.All = append(e.All, nameChoice{entity.Name, entity.Kind})
	}
	v.Edit = e
	return e, nil
}

// afterEdit is the address of the chapter that was corrected, at the event.
func (v *view) afterEdit(chapter int, event int64) error {
	to := pageAt(v.Upto, "/chapters/"+strconv.Itoa(chapter))
	if event != 0 {
		to += "#event-" + formatID(event)
	}
	return redirect(to)
}

func (s *Server) editEvent(v *view, r *http.Request) error {
	e, err := v.started(r)
	if err != nil {
		return err
	}
	if e.ID == 0 {
		e.Event = novel.CheckedEvent{Event: novel.Event{Type: "stat", Change: "none", Source: "system", Time: "now"}}
	} else if e.Event, e.Note, err = s.Editor.Event(e.ID); err != nil {
		return unknownIfGone(err)
	}
	e.Corrected = e.Event.Corrected || e.Event.Dropped
	if r.Method != http.MethodPost {
		return nil
	}

	e.Note = strings.TrimSpace(r.PostFormValue("note"))
	if r.PostFormValue("do") == "remove" && e.ID != 0 {
		if err := s.Editor.CorrectEvent(r.Context(), e.ID, nil, e.Note); err != nil {
			return err
		}
		return v.afterEdit(e.Chapter, 0)
	}
	e.Event.Event, err = postedEvent(r, e.Names)
	if err != nil {
		e.Error = err.Error()
		return nil
	}
	if e.ID == 0 {
		err = s.Editor.AddEvent(r.Context(), e.Chapter, e.Event.Event, e.Note)
	} else {
		err = s.Editor.CorrectEvent(r.Context(), e.ID, &e.Event.Event, e.Note)
	}
	if err != nil {
		return err
	}
	return v.afterEdit(e.Chapter, e.ID)
}

// postedEvent reads the form of an event. The names are those that its chapter
// lists.
func postedEvent(r *http.Request, listed []string) (novel.Event, error) {
	field := func(name string) string { return strings.TrimSpace(r.PostFormValue(name)) }
	e := novel.Event{Type: field("type"), Change: field("change"), Label: field("label"), Source: field("source"), Time: field("time"),
		Temporary: field("temporary"), Summary: field("summary"), Evidence: field("evidence"), Values: []novel.Value{}}
	kinds := r.PostForm["kind"]
	for i, attribute := range r.PostForm["attribute"] {
		if i >= len(r.PostForm["value"]) || i >= len(kinds) {
			break
		}
		value := novel.Value{Attribute: strings.TrimSpace(attribute), Value: strings.TrimSpace(r.PostForm["value"][i]), Kind: kinds[i]}
		if value.Attribute != "" || value.Value != "" {
			e.Values = append(e.Values, value)
		}
	}

	var problems []error
	name := func(what string, required bool) string {
		text := field(what)
		if text == "" {
			if required {
				problems = append(problems, fmt.Errorf("name the %s", what))
			}
			return ""
		}
		i := slices.IndexFunc(listed, func(l string) bool { return textmatch.Normalize(l) == textmatch.Normalize(text) })
		if i < 0 {
			problems = append(problems, fmt.Errorf("the chapter does not list %q: add the name to the chapter first", text))
			return text
		}
		return listed[i]
	}
	e.Subject, e.Object, e.Owner, e.Speaker = name("subject", true), name("object", false), name("owner", false), name("speaker", false)
	for _, choice := range []struct {
		value string
		from  []string
	}{{e.Type, novel.EventTypes}, {e.Change, novel.Changes}, {e.Source, novel.Sources}, {e.Time, novel.Times}} {
		if !slices.Contains(choice.from, choice.value) {
			problems = append(problems, fmt.Errorf("%q is none of %s", choice.value, strings.Join(choice.from, ", ")))
		}
	}
	for _, value := range e.Values {
		if value.Attribute == "" || value.Value == "" {
			problems = append(problems, errors.New("a value needs an attribute, and an attribute a value"))
		}
		if !slices.Contains(novel.ValueKinds, value.Kind) {
			problems = append(problems, fmt.Errorf("%q is no kind of value", value.Kind))
		}
	}
	if e.Summary == "" {
		problems = append(problems, errors.New("say in a sentence what the chapter states"))
	}
	return e, errors.Join(problems...)
}

func (s *Server) editEntity(v *view, r *http.Request) error {
	e, err := v.started(r)
	if err != nil {
		return err
	}
	if e.ID == 0 {
		e.Entity = novel.CheckedEntity{Entity: novel.Entity{Named: true, Kind: "character"}}
	} else if e.Entity, e.Note, err = s.Editor.Entity(e.ID); err != nil {
		return unknownIfGone(err)
	}
	e.Corrected = e.Entity.Corrected || e.Entity.Dropped
	if r.Method != http.MethodPost {
		return nil
	}

	field := func(name string) string { return strings.TrimSpace(r.PostFormValue(name)) }
	e.Note = field("note")
	if field("do") == "remove" && e.ID != 0 {
		if err := s.Editor.CorrectEntity(r.Context(), e.ID, nil, "", "", e.Note); err != nil {
			return err
		}
		return v.afterEdit(e.Chapter, 0)
	}
	now := novel.Entity{Name: field("name"), Named: field("named") != "", Kind: field("kind"), Description: field("description"), Aliases: []string{}}
	for alias := range strings.Lines(r.PostFormValue("aliases")) {
		if alias = strings.TrimSpace(alias); alias != "" {
			now.Aliases = append(now.Aliases, alias)
		}
	}
	is := field("is")
	e.Entity.Entity, e.Entity.Is, e.Entity.IsKind = now, is, field("is_kind")
	switch {
	case now.Name == "":
		e.Error = "give the name, or a short description if the chapter gives none"
	case !slices.Contains(novel.EntityKinds, now.Kind) || is != "" && !slices.Contains(novel.EntityKinds, e.Entity.IsKind):
		e.Error = "pick a kind from the list"
	case is != "" && e.ID == 0:
		e.Error = "add the name first, and say then who it is"
	}
	if e.Error != "" {
		return nil
	}
	if e.ID == 0 {
		err = s.Editor.AddEntity(r.Context(), e.Chapter, now, e.Note)
	} else {
		if is == "" {
			e.Entity.IsKind = ""
		}
		err = s.Editor.CorrectEntity(r.Context(), e.ID, &now, is, e.Entity.IsKind, e.Note)
	}
	if err != nil {
		return err
	}
	return v.afterEdit(e.Chapter, 0)
}

func unknownIfGone(err error) error {
	if errors.Is(err, corrections.ErrGone) {
		return errUnknown
	}
	return err
}

// choice returns a name as the forms write it, which Find of a book reads.
func (c nameChoice) String() string { return fmt.Sprintf("%s (%s)", c.Text, c.Kind) }

func (v *view) choice(id names.Name) nameChoice {
	return nameChoice{v.book.Spelling(id), v.book.Kind(id)}
}

// pick returns the one name that a person means by text.
func (v *view) pick(text string) (names.Name, error) {
	switch found := v.book.Find(strings.TrimSpace(text)); len(found) {
	case 0:
		return names.Name{}, fmt.Errorf("no chapter that you have read lists %q", text)
	case 1:
		return found[0], nil
	default:
		var options []string
		for _, id := range found {
			options = append(options, v.choice(id).String())
		}
		return names.Name{}, fmt.Errorf("%q names several things, say which: %s", text, strings.Join(options, " or "))
	}
}

func (s *Server) editNames(v *view, r *http.Request) error {
	id, err := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
	if err != nil {
		return errUnknown
	}
	i, ok := v.owner[id]
	if !ok {
		return errUnknown
	}
	entity := v.entities[i]
	e := &editView{ID: id, Target: refView{Text: entity.Name, ID: entity.Mentions[0]}}
	v.Edit = e
	for _, other := range v.entities {
		if !isNarrator(other) {
			e.All = append(e.All, nameChoice{other.Name, other.Kind})
		}
	}
	for _, name := range entity.Names {
		if v.book.Has(name) && !isNarrator(entity) {
			e.Own = append(e.Own, v.choice(name))
		}
	}
	for _, d := range v.decisions {
		if !slices.Contains(entity.Names, d.A) && !slices.Contains(entity.Names, d.B) || !v.book.Has(d.A) || !v.book.Has(d.B) {
			continue
		}
		decided := decisionView{A: v.choice(d.A), B: v.choice(d.B), Verdict: d.Verdict, From: d.From, By: d.By, Pair: pairText(d.Pair)}
		if d.From > v.Upto {
			// That two names belong together is what a later chapter reveals.
			continue
		}
		if d.Seen <= v.Upto {
			decided.Reason = d.Reason
		}
		e.Decided = append(e.Decided, decided)
	}
	if r.Method != http.MethodPost {
		return nil
	}

	back := redirect(pageAt(v.Upto, "/edit/names?id="+formatID(id)))
	if forget := r.PostFormValue("forget"); forget != "" {
		for _, d := range v.decisions {
			if pairText(d.Pair) == forget {
				if err := s.Editor.Forget(r.Context(), d.Pair); err != nil {
					return err
				}
			}
		}
		return back
	}
	e.Typed = strings.TrimSpace(r.PostFormValue("other"))
	verdict := names.Verdict(r.PostFormValue("verdict"))
	a, errA := v.pick(r.PostFormValue("name"))
	b, errB := v.pick(e.Typed)
	from := 0
	if value := strings.TrimSpace(r.PostFormValue("from")); value != "" {
		if from, err = chapterNumber(value); err != nil {
			e.Error = err.Error()
			return nil
		}
	}
	switch {
	case errA != nil || errB != nil:
		e.Error = cmp.Or(errA, errB).Error()
	case a == names.Narrator || b == names.Narrator:
		e.Error = "chapters can have different narrators: say on the page of a chapter who tells it"
	case a == b:
		e.Error = "both are the same name already"
	case verdict != names.Same && verdict != names.Different:
		e.Error = "say whether the two are the same"
	}
	if e.Error != "" {
		return nil
	}
	d := names.Decision{Pair: names.NewPair(a, b), Verdict: verdict, By: names.ByPerson}
	if verdict == names.Same {
		d.From = from
	}
	if err := s.Editor.Decide(r.Context(), d); err != nil {
		return err
	}
	return back
}

// editLinks says what a place or a faction lies in and belongs to.
func (s *Server) editLinks(v *view, r *http.Request) error {
	id, err := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
	if err != nil {
		return errUnknown
	}
	i, ok := v.owner[id]
	if !ok || !names.Links(v.entities[i].Kind) {
		return errUnknown
	}
	entity := v.entities[i]
	e := &editView{ID: id, Target: v.nameOf(i)}
	v.Edit = e
	for j, other := range v.entities {
		if j != i && names.Links(other.Kind) {
			e.All = append(e.All, nameChoice{other.Name, other.Kind})
		}
	}
	outer := names.OuterOf(v.entities)
	stated := map[string]names.Sorting{}
	for _, l := range v.sortings {
		if !names.IsLink(l.Field) || !slices.Contains(entity.Names, l.Name) || l.From > v.Upto {
			continue
		}
		// The name of something that no chapter up to this one has stays hidden.
		to, ok := outer.Find(l)
		if !ok {
			continue
		}
		key := strings.Join([]string{l.Key, l.Family, l.Field, strconv.Itoa(l.From)}, "\n")
		stated[key] = l
		e.Links = append(e.Links, linkView{Says: linkWords[l.Field][l.Former()], Outer: v.nameOf(to), From: l.From, By: l.By, Key: key})
	}
	if r.Method != http.MethodPost {
		return nil
	}

	back := redirect(pageAt(v.Upto, "/edit/links?id="+formatID(id)))
	if forget := r.PostFormValue("forget"); forget != "" {
		// A form sends line breaks as CR and LF.
		if l, ok := stated[strings.ReplaceAll(forget, "\r\n", "\n")]; ok {
			if err := s.Editor.Unlink(r.Context(), l); err != nil {
				return err
			}
		}
		return back
	}
	e.Typed = strings.TrimSpace(r.PostFormValue("other"))
	field, over := strings.CutSuffix(r.PostFormValue("says"), " over")
	from := 0
	if value := strings.TrimSpace(r.PostFormValue("from")); value != "" {
		if from, err = chapterNumber(value); err != nil {
			e.Error = err.Error()
			return nil
		}
	}
	other, err := v.pick(e.Typed)
	to := slices.IndexFunc(v.entities, func(e names.Entity) bool { return names.Links(e.Kind) && slices.Contains(e.Names, other) })
	switch {
	case !names.IsLink(field):
		e.Error = "say whether it lies in the other or belongs to it"
	case err != nil:
		e.Error = err.Error()
	case to < 0:
		e.Error = fmt.Sprintf("%q is no place or faction", e.Typed)
	case from > v.Upto:
		e.Error = fmt.Sprintf("this page only takes what is known by chapter %d", v.Upto)
	case !over && v.book.Circular(field, entity.Names[0], other, from):
		e.Error = fmt.Sprintf("%s is the same or inside of %s already", v.entities[to].Name, entity.Name)
	}
	if e.Error != "" {
		return nil
	}
	if err := s.Editor.Link(r.Context(), v.book.Linked(field, entity, v.entities[to], from, over)); err != nil {
		return err
	}
	return back
}

func pairText(p names.Pair) string {
	return strings.Join([]string{p.A.Key, p.A.Family, p.B.Key, p.B.Family}, "\n")
}

// editNarrator says who tells a chapter that does not name its narrator.
func (s *Server) editNarrator(v *view, r *http.Request) error {
	e, err := v.started(r)
	if err != nil {
		return err
	}
	if !v.untold(e.Chapter) {
		return errUnknown
	}
	if id, ok := v.narrators[e.Chapter]; ok && v.book.Has(id) {
		e.Typed = v.choice(id).String()
	}
	if r.Method != http.MethodPost {
		return nil
	}
	e.Typed = strings.TrimSpace(r.PostFormValue("name"))
	var id names.Name
	if e.Typed != "" {
		if id, err = v.pick(e.Typed); err != nil {
			e.Error = err.Error()
			return nil
		}
	}
	if err := s.Editor.SetNarrator(r.Context(), id, []int{e.Chapter}); err != nil {
		return err
	}
	return v.afterEdit(e.Chapter, 0)
}

// untold reports whether a chapter has a narrator that it does not name.
func (v *view) untold(chapter int) bool {
	return slices.ContainsFunc(v.listed, func(l codex.Listed) bool {
		return l.Chapter == chapter && l.Is == "" && names.Of(l.Name, l.Kind) == names.Narrator
	})
}

func (s *Server) corrections(v *view, r *http.Request) error {
	all, err := s.Editor.Corrections(v.Upto)
	if err != nil {
		return err
	}
	v.Edit = &editView{Corrections: all}
	if r.Method != http.MethodPost {
		return nil
	}
	chapter, errChapter := chapterNumber(r.PostFormValue("chapter"))
	number, errNumber := strconv.Atoi(r.PostFormValue("number"))
	if errChapter != nil || errNumber != nil || chapter > v.Upto {
		return errUnknown
	}
	if err := s.Editor.Undo(r.Context(), chapter, r.PostFormValue("of"), number); err != nil {
		return unknownIfGone(err)
	}
	return redirect(pageAt(v.Upto, "/corrections"))
}
