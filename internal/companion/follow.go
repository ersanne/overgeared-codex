package companion

import (
	"cmp"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// FollowCookie remembers whom the timeline follows.
const FollowCookie = "follow"

// maxFollowed is how many characters the timeline can follow at once: as many
// lines as can be told apart.
const maxFollowed = 5

// followed returns whom the reader chose to follow, each by the ID of a
// mention. It is empty for a reader who leaves that to the timeline.
func followed(r *http.Request) []int64 {
	c, err := r.Cookie(FollowCookie)
	if err != nil {
		return nil
	}
	return parseFollowed(strings.Split(c.Value, "."))
}

// parseFollowed returns the IDs among the words, each once. If there are too
// many, the first ones go, because the last one was just added.
func parseFollowed(words []string) []int64 {
	var ids []int64
	for _, word := range words {
		if id, err := strconv.ParseInt(word, 10, 64); err == nil && id > 0 && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids[max(0, len(ids)-maxFollowed):]
}

// followed returns the places of the characters that the timeline draws: those
// whom the reader chose, and otherwise the ones who appear most. chosen says
// which of the two it is.
func (k *known) followed(ids []int64) (all []int, chosen bool) {
	for _, id := range ids {
		// Two names that the reader chose can have turned out to be one, and
		// one can be from a chapter after the bookmark.
		if i, ok := k.owner[id]; ok && !slices.Contains(all, i) && len(k.state(i).Levels()) > 0 {
			all = append(all, i)
		}
	}
	if len(all) > 0 {
		return all, true
	}
	for i, e := range k.entities {
		if len(all) == leads {
			break
		}
		if e.Kind == "character" && !isNarrator(e) && len(k.state(i).Levels()) > 1 {
			all = append(all, i)
		}
	}
	return all, false
}

// setFollowed adds a character to those whom the timeline follows, or takes
// one off. A form that sets them all follows those it names, or the first ones
// of the order it asks for. A form without a character goes back to those who
// appear most.
//
// The change is worked out as of the bookmark and not as of the page, because
// the page can be about a chapter that does not know everybody yet.
func (s *Server) setFollowed(w http.ResponseWriter, r *http.Request) {
	if !own(r) {
		http.Error(w, "whom to follow is only set from these pages", http.StatusForbidden)
		return
	}
	n, err := chapterNumber(r.PostFormValue("view"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	who := parseFollowed(r.PostForm["who"])
	by := r.PostFormValue("by")
	if by == "presence" {
		who = nil
	}
	var words []string
	if len(who) > 0 || by == "level" || by == "lately" {
		upto, ok := bookmark(r)
		if !ok {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		k, err := s.known(r.Context(), upto)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		all, _ := k.followed(followed(r))
		switch {
		case by == "level" || by == "lately":
			all = k.foremost(by, upto)
		case r.PostFormValue("set") != "":
			all = k.chosen(all, who)
		default:
			if i, ok := k.owner[who[0]]; ok {
				without := slices.DeleteFunc(slices.Clone(all), func(j int) bool { return j == i })
				if r.PostFormValue("off") == "" {
					without = append(without, i)
				}
				all = without
			}
		}
		for _, i := range all[max(0, len(all)-maxFollowed):] {
			words = append(words, formatID(k.entities[i].Mentions[0]))
		}
	}
	c := &http.Cookie{Name: FollowCookie, Value: strings.Join(words, "."), Path: "/", MaxAge: 365 * 24 * 60 * 60, HttpOnly: true, SameSite: http.SameSiteLaxMode}
	if len(words) == 0 {
		c.MaxAge = -1
	}
	http.SetCookie(w, c)
	http.Redirect(w, r, pageAt(n, r.PostFormValue("page")), http.StatusSeeOther)
}

// chosen returns the places of those whom a form names. Whoever is followed
// already keeps their place, and with it the colour of their line.
func (k *known) chosen(followed []int, who []int64) []int {
	var named []int
	for _, id := range who {
		if i, ok := k.owner[id]; ok && !slices.Contains(named, i) {
			named = append(named, i)
		}
	}
	all := slices.DeleteFunc(slices.Clone(followed), func(i int) bool { return !slices.Contains(named, i) })
	for _, i := range named {
		if !slices.Contains(all, i) {
			all = append(all, i)
		}
	}
	return all
}

// drawable returns the places of the characters whom the timeline can follow:
// those with a stated level, the most present first.
func (k *known) drawable() []int {
	var all []int
	for i, e := range k.entities {
		if e.Kind == "character" && !isNarrator(e) && len(k.state(i).Levels()) > 0 {
			all = append(all, i)
		}
	}
	return all
}

// foremost returns the characters with the highest levels, or those whom the
// last chapters name most.
func (k *known) foremost(by string, upto int) []int {
	all := k.drawable()
	v := &view{Upto: upto, known: k}
	rank := map[int]int{}
	for _, i := range all {
		if by == "level" {
			points := k.state(i).Levels()
			rank[i] = points[len(points)-1].Level
		} else {
			rank[i] = v.recent(i)
		}
	}
	slices.SortStableFunc(all, func(x, y int) int { return cmp.Compare(rank[y], rank[x]) })
	return all[:min(len(all), maxFollowed)]
}

// whomView is the page on which the reader chooses whom the timeline follows.
// Like the timeline, it knows the chapters up to the bookmark.
type whomView struct {
	// Back is the page that the choice leads back to.
	Back   string
	People []whomRow
	// Most is how many can be followed at once.
	Most int
}

type whomRow struct {
	ID    int64
	Name  string
	Class string
	Side  string
	Level int
	// Line is the class of the line of somebody who is followed, or empty.
	Line string
	// Path draws the levels, in a box of 100 by 24.
	Path string
	// Search is what a search looks at.
	Search string
}

func (s *Server) whom(v *view, r *http.Request) error {
	later := v
	if v.Bookmark != v.Upto {
		k, err := s.known(r.Context(), v.Bookmark)
		if err != nil {
			return err
		}
		later = &view{Upto: v.Bookmark, known: k}
	}
	w := &whomView{Back: strings.TrimPrefix(pageAt(v.Upto, r.FormValue("back")), "/"+strconv.Itoa(v.Upto)), Most: maxFollowed}
	followed, _ := later.followed(v.Follow)
	now := later.roster()
	c := &chartView{Right: 100, Top: 2, Bottom: 22, from: 1, to: v.Bookmark, max: 1}
	people := later.drawable()
	for _, i := range people {
		for _, p := range later.state(i).Levels() {
			c.max = max(c.max, p.Level)
		}
	}
	// Whoever is followed stands at the top.
	for _, i := range later.chosen(followed, later.mentionsOf(people)) {
		e := later.entities[i]
		points := later.state(i).Levels()
		row := whomRow{ID: e.Mentions[0], Name: e.Name, Class: now[i].Class.Text, Level: points[len(points)-1].Level, Path: c.path(points)}
		if at := slices.Index(followed, i); at >= 0 {
			row.Line = "s" + strconv.Itoa(at+1)
		}
		if sides := later.sides(i); len(sides) > 0 {
			row.Side = later.Link(sides[0].To).Text
		}
		row.Search = strings.Join(append(spellings(e), row.Class, row.Side), "|")
		w.People = append(w.People, row)
	}
	v.Whom = w
	return nil
}

// mentionsOf returns the IDs of the entities at the places.
func (k *known) mentionsOf(places []int) []int64 {
	ids := make([]int64, len(places))
	for n, i := range places {
		ids[n] = k.entities[i].Mentions[0]
	}
	return ids
}

// followView offers to follow a character, or no longer to.
type followView struct {
	ID int64
	// On is true if the timeline follows the character by choice or by itself.
	On bool
}

// Following returns the button for a character.
func (v *view) Following(id int64) *followView {
	if v.Timeline == nil {
		return nil
	}
	return &followView{ID: id, On: slices.ContainsFunc(v.Timeline.Series, func(s seriesView) bool { return s.ID == id && s.Follow != 0 })}
}
