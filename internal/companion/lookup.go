package companion

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"overgeared-codex/internal/fold"
	"overgeared-codex/internal/names"
	"overgeared-codex/internal/novel"
	"overgeared-codex/internal/textmatch"
)

// accented are the Latin letters that carry a mark, by the letter without it.
var accented = func() map[rune]rune {
	all := map[rune]rune{}
	for plain, marked := range map[rune]string{
		'a': "àáâãäåāăą", 'c': "çćĉċč", 'd': "ď", 'e': "èéêëēĕėęě", 'g': "ĝğġģ", 'h': "ĥ",
		'i': "ìíîïĩīĭį", 'j': "ĵ", 'k': "ķ", 'l': "ĺļľ", 'n': "ñńņň", 'o': "òóôõöōŏő",
		'r': "ŕŗř", 's': "śŝşš", 't': "ţť", 'u': "ùúûüũūŭůűų", 'w': "ŵ", 'y': "ýÿŷ", 'z': "źżž",
	} {
		for _, r := range marked {
			all[r] = plain
		}
	}
	return all
}()

// plain removes what does not matter to a search: case, quotes, accents and
// spacing.
func plain(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		if p, ok := accented[r]; ok {
			return p
		}
		return r
	}, textmatch.Normalize(s))
}

// spellings returns the name of an entity and every form the chapters use.
func spellings(e names.Entity) []string {
	all := []string{e.Name}
	for _, s := range e.Spellings {
		all = append(all, s.Text)
	}
	return all
}

const (
	// listedFirst is how many entities of a kind a list holds until all of them
	// are asked for.
	listedFirst = 20
	// kindNames is how many names stand for a kind before one is picked.
	kindNames = 3
)

// entities answers with the kinds of entities, or with the rows that the
// address asks for. An address that looks one up leads to its page if exactly
// one has that name, unless it asks for the rows themselves.
func (s *Server) entities(v *view, r *http.Request) error {
	v.Query = r.FormValue("q")
	query := plain(v.Query)
	if query != "" && r.FormValue("rows") == "" {
		var exact []int64
		for _, e := range v.entities {
			if slices.ContainsFunc(spellings(e), func(name string) bool { return plain(name) == query }) {
				exact = append(exact, e.Mentions[0])
			}
		}
		if len(exact) == 1 {
			return redirect(pageAt(v.Upto, "/entities/"+formatID(exact[0])))
		}
	}

	words := strings.Fields(query)
	v.Kinds = byKind(v.rows())
	if kind := r.FormValue("kind"); slices.ContainsFunc(v.Kinds, func(k kindView) bool { return k.Kind == kind }) {
		v.Kind = kind
	}
	v.Asked = len(words) > 0 || v.Kind != ""
	v.Sort = pickedSort(v.Kind, r.FormValue("sort"))
	address := func(kind, sort string, all bool) string {
		q := url.Values{"kind": {kind}}
		set(q, "sort", sort)
		set(q, "q", v.Query)
		if all {
			q.Set("all", "1")
		}
		return pageAt(v.Upto, "/entities?"+q.Encode())
	}
	var now []rosterNow
	if v.Asked {
		now = v.roster()
	}
	for i := range v.Kinds {
		k := &v.Kinds[i]
		for _, row := range k.Entities[:min(len(k.Entities), kindNames)] {
			k.Names = append(k.Names, row.Entity.Name)
		}
		var found []rowView
		for _, row := range k.Entities {
			all := plain(strings.Join(spellings(row.Entity), "|"))
			if !slices.ContainsFunc(words, func(word string) bool { return !strings.Contains(all, word) }) {
				found = append(found, row)
			}
		}
		k.Matches = len(found)
		if !v.Asked || v.Kind != "" && v.Kind != k.Kind {
			continue
		}
		if v.Kind != "" {
			counts := map[string]int{}
			for _, row := range found {
				counts[row.Entity.Sort]++
			}
			v.Sorts = sortChoices(v.Kind, counts, v.Sort, func(sort string) string { return address(v.Kind, sort, false) })
			if v.Sort != "" {
				found = slices.DeleteFunc(found, func(row rowView) bool { return row.Entity.Sort != v.Sort })
			}
		}
		k.Listed = len(found)
		v.Shown += k.Listed
		if r.FormValue("all") == "" || v.Kind == "" {
			found = found[:min(len(found), listedFirst)]
		}
		links := v.linksOf(k.Kind)
		if links != nil && v.Kind != "" && len(found) == k.Listed {
			found = v.arranged(links, found)
		}
		for n := range found {
			i := v.owner[found[n].ID]
			found[n].Now = now[i]
			if to, ok := links[i]; ok {
				found[n].Outer = v.nameOf(to)
			}
		}
		k.Rows = found
		if len(found) < k.Listed {
			k.All = address(k.Kind, v.Sort, true)
		}
	}
	return nil
}

// arranged returns the rows as a tree by the links.
func (v *view) arranged(links map[int]int, rows []rowView) []rowView {
	at := map[int]rowView{}
	listed := make([]int, len(rows))
	for n, row := range rows {
		listed[n] = v.owner[row.ID]
		at[listed[n]] = row
	}
	all := make([]rowView, 0, len(rows))
	for _, b := range asTree(links, listed) {
		row := at[b.entity]
		row.Depth = b.depth
		all = append(all, row)
	}
	return all
}

// AliasList returns the other names in one line.
func (r rowView) AliasList() string {
	all := make([]string, len(r.Aliases))
	for i, a := range r.Aliases {
		all[i] = a.Text
	}
	return strings.Join(all, ", ")
}

// rosterNow is what the list shows of an entity beside its name, each as
// stated last: the class and level of a character or monster, the holder of
// an item or skill, and the rating of an item.
type rosterNow struct {
	Class       refView
	ClassClaim  bool
	Level       gauge
	Holder      refView
	HolderClaim bool
	Rating      gauge
}

// gauge is a stated value, empty if there is none.
type gauge struct {
	Value string
	// Note says why the value is not to be taken as it stands, or is empty.
	Note string
	// rank keeps a claim from replacing what is stated as fact, and a vague
	// level from replacing an exact one.
	rank int
}

// state takes the statement unless the value held ranks higher. A level is
// expected to be a number, a rating is a word.
func (g *gauge) state(s fold.Statement, number bool) {
	rank, note := 2, ""
	if s.Claim() {
		rank, note = 0, "claimed"
	} else if _, exact := s.Exact(); number && !exact {
		rank, note = 1, "not exact"
	}
	if g.Value == "" || rank >= g.rank {
		*g = gauge{s.Value, note, rank}
	}
}

// roster returns a rosterNow for every entity, in the order of the entities.
// It reads the events once, and by the rules of fold.Of only those count that
// are about the present, hold outside a passing state and have no problem.
func (v *view) roster() []rosterNow {
	all := make([]rosterNow, len(v.entities))
	// A holder is only claimed if no statement of the tie comes from the
	// narrator or the game system.
	type tie struct {
		held   int
		holder string
	}
	stated := map[tie]bool{}
	held := make([]int, len(v.entities)) // the chapter that names the holder last
	for _, e := range v.events {
		if e.Doubtful() || e.Time != "now" || e.Temporary != "" {
			continue
		}
		subject, isSubject := v.owner[e.SubjectID]
		object, isObject := v.owner[e.ObjectID]
		if e.Object != "" && slices.Contains(novel.LinkTypes, e.Type) {
			if isSubject && e.Type == "class" && !fold.Ends(e) {
				all[subject].Class = v.ref(e.ObjectID, e.Object)
				if isObject {
					all[subject].Class.Text, all[subject].Class.Known = v.entities[object].Name, ""
				}
				all[subject].ClassClaim = e.Source == "speech"
			}
			if isObject && !(isSubject && subject == object) && (e.Type == "item" || e.Type == "skill") && v.entities[object].Kind == e.Type {
				holder := refView{Text: e.Subject}
				key := tie{object, textmatch.Normalize(e.Subject)}
				if isSubject {
					holder = refView{Text: v.entities[subject].Name, ID: v.entities[subject].Mentions[0]}
					key.holder = "#" + strconv.Itoa(subject)
				}
				if fold.Ends(e) {
					if at := all[object].Holder; at.ID == holder.ID && at.Text == holder.Text {
						all[object].Holder, all[object].HolderClaim = refView{}, false
					}
					continue
				}
				stated[key] = stated[key] || e.Source != "speech"
				all[object].Holder, all[object].HolderClaim = holder, !stated[key]
				held[object] = e.Chapter
			}
			continue
		}
		if !isSubject || e.Object != "" || e.Type == "combat" || e.Type == "comparison" {
			continue
		}
		kind := v.entities[subject].Kind
		for _, value := range e.Values {
			if value.Amount() {
				continue
			}
			s := fold.Statement{Value: value.Value, Source: e.Source}
			switch attribute := textmatch.Normalize(value.Attribute); {
			case attribute == "level" && (kind == "character" || kind == "monster"):
				all[subject].Level.state(s, true)
			case attribute == "rating" && kind == "item":
				s.Value = fold.Rating(s.Value)
				all[subject].Rating.state(s, false)
			}
		}
	}
	for i, now := range all {
		if v.entities[i].Kind != "item" || now.Holder.Text == "" {
			continue
		}
		over := v.fate(i).Gone()
		if who, ok := v.owner[now.Holder.ID]; ok && !over {
			f := v.fate(who)
			over = f.Gone() && held[i] <= f.Dead
		}
		if over {
			all[i].Holder, all[i].HolderClaim = refView{}, false
		}
	}
	return all
}

// indexEntry is an entity as a search as you type needs it.
type indexEntry struct {
	ID       int64    `json:"id"`
	Name     string   `json:"name"`
	Kind     string   `json:"kind"`
	Aliases  []string `json:"aliases"`
	Chapters int      `json:"chapters"`
}

// index answers with every entity, the most mentioned first.
func (s *Server) index(w http.ResponseWriter, r *http.Request) {
	v, err := s.view(r)
	if err != nil {
		render(w, "", v, err)
		return
	}
	entries := []indexEntry{}
	for i := range v.entities {
		row := v.row(i)
		entry := indexEntry{ID: row.ID, Name: row.Entity.Name, Kind: row.Entity.Kind, Aliases: []string{}, Chapters: row.Entity.Chapters}
		for _, alias := range row.Aliases {
			entry.Aliases = append(entry.Aliases, alias.Text)
		}
		entries = append(entries, entry)
	}
	w.Header().Set("Content-Type", "application/json")
	// An error here means that the reader is gone.
	_ = json.NewEncoder(w).Encode(entries)
}
