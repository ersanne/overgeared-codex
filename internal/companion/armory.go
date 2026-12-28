package companion

import (
	"cmp"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"overgeared-codex/internal/fold"
)

const (
	// shownItems is how many items the armory lists at first.
	shownItems = 60
	// windowValues is how many values an item shows there, and the overview of
	// something that is no person.
	windowValues = 4
	// shownHands is how many holders the armory offers to pick from.
	shownHands = 10
)

// armoryView is the page of the items, each a line that opens.
type armoryView struct {
	Items []itemView
	Total int
	// Show is empty for the list and "arms" for the drawing of the weapons, and
	// Parts are the two, or empty if there are too few weapons to draw.
	Show  string
	Parts []choice
	// Arms draws the weapons among all of them, or is nil for too few.
	Arms *armsView
	// Picked is what is shown beside the list, and Window what a row says of
	// it. Opened is true if the address names it, and Back leads to the list
	// without it.
	Picked *entityView
	Window *itemView
	Opened bool
	Back   string
	// More is the address that shows all, or empty.
	More     string
	Rating   string
	Ratings  []choice
	Sort     string
	Sorts    []choice
	Holder   int64
	HeldBy   string
	Holders  []choice
	Selected bool
}

type itemView struct {
	rowView
	// Rating is as the chapters word it, and Tint the word that has a colour.
	Rating string
	Tint   string
	Values []fold.Stat
	// Does is what the latest chapter that describes the item says it does.
	Does string
	// Holder is who has it, as stated last, and Before who had it.
	Holder      refView
	HolderClaim bool
	Others      int
	Before      []refView
	// Address leads to the list with this one beside it, and On is true if it
	// is.
	Address string
	On      bool
	rank    int
	held    []int64
}

// ratings are the words by which the armory sorts, the highest first. A
// rating that is a mix or carries a remark counts as the first word it has.
var ratings = []string{"myth", "legendary", "unique", "epic", "rare", "normal"}

// ratingOf returns the word of ratings that a stated rating has, or an empty
// string.
func ratingOf(stated string) string {
	words := strings.FieldsFunc(plain(stated), func(r rune) bool { return r < 'a' || r > 'z' })
	for _, word := range words {
		if slices.Contains(ratings, word) {
			return word
		}
	}
	return ""
}

// telling are the attributes that an item is judged by, the first one first.
var telling = []string{"attack power", "physical attack power", "magic attack power", "defense", "damage", "health", "all stats", "attack speed", "strength",
	"agility", "dexterity", "intelligence", "stamina", "movement speed", "magic resistance", "accuracy", "cooldown", "duration", "durability", "required level", "enhancement", "price", "weight"}

func (s *Server) armory(v *view, r *http.Request) error {
	a := &armoryView{Rating: r.FormValue("rating"), Sort: pickedSort("item", r.FormValue("sort"))}
	a.Holder = v.picked(r.FormValue("holder"))
	if a.Rating != "other" && !slices.Contains(ratings, a.Rating) {
		a.Rating = ""
	}
	a.Selected = a.Rating != "" || a.Sort != "" || a.Holder != 0
	address := func(show, rating, sort string, holder int64, all bool, of int64) string {
		q := url.Values{}
		set(q, "rating", rating)
		set(q, "sort", sort)
		if holder != 0 {
			q.Set("holder", formatID(holder))
		}
		if all {
			q.Set("all", "1")
		}
		set(q, "show", show)
		if of != 0 {
			q.Set("of", formatID(of))
		}
		return withQuery(pageAt(v.Upto, "/armory"), q)
	}

	// Each filter counts what the others leave.
	counts, sorted, hands := map[string]int{}, map[string]int{}, map[int64]int{}
	names := map[int64]string{}
	for i, e := range v.entities {
		if e.Kind != "item" {
			continue
		}
		item := v.item(i)
		word := cmp.Or(item.Tint, "other")
		if item.rank < 0 && len(item.Values) == 0 {
			// The chapters say nothing of it that a window could show.
			continue
		}
		held := a.Holder == 0 || slices.Contains(item.held, a.Holder)
		rated, sort := a.Rating == "" || a.Rating == word, a.Sort == "" || a.Sort == e.Sort
		if held && sort {
			counts[word]++
		}
		if held && rated {
			sorted[e.Sort]++
		}
		if !rated || !sort {
			continue
		}
		for _, id := range item.held {
			hands[id]++
			names[id] = v.entities[v.owner[id]].Name
		}
		if held {
			a.Items = append(a.Items, item)
		}
	}
	slices.SortStableFunc(a.Items, func(x, y itemView) int { return cmp.Compare(y.rank, x.rank) })
	a.Total, a.Arms = len(a.Items), v.arms(a.Items)
	all := r.FormValue("all") != ""
	of := v.picked(r.FormValue("of"))
	at := slices.IndexFunc(a.Items, func(item itemView) bool { return item.ID == of })
	a.Opened, at = at >= 0, max(0, at)
	if !all && a.Total > shownItems {
		// What is picked stays in the list.
		a.Items = append(slices.Clip(a.Items[:shownItems]), a.Items[max(at, shownItems):max(at+1, shownItems)]...)
		at = min(at, len(a.Items)-1)
		a.More = address("", a.Rating, a.Sort, a.Holder, true, 0)
	}
	for i := range a.Items {
		a.Items[i].On, a.Items[i].Address = i == at, address("", a.Rating, a.Sort, a.Holder, all, a.Items[i].ID)
	}
	if len(a.Items) > 0 {
		a.Window, a.Picked = &a.Items[at], v.brief(v.owner[a.Items[at].ID])
	}
	a.Back = address("", a.Rating, a.Sort, a.Holder, all, 0)
	if a.Arms != nil {
		if r.FormValue("show") == "arms" {
			a.Show = "arms"
		}
		a.Parts = []choice{
			{Label: "Items", Address: address("", a.Rating, a.Sort, a.Holder, false, 0), On: a.Show == ""},
			{Label: "The rise of arms", Value: "arms", Address: address("arms", a.Rating, a.Sort, a.Holder, false, 0), On: a.Show == "arms"}}
	}

	a.Ratings = []choice{{Label: "all", On: a.Rating == "", Address: address(a.Show, "", a.Sort, a.Holder, false, 0)}}
	for _, word := range append(slices.Clone(ratings), "other") {
		if counts[word] > 0 || word == a.Rating {
			a.Ratings = append(a.Ratings, choice{Label: word, Value: word, Count: counts[word], On: word == a.Rating, Address: address(a.Show, word, a.Sort, a.Holder, false, 0)})
		}
	}
	a.Sorts = sortChoices("item", sorted, a.Sort, func(sort string) string { return address(a.Show, a.Rating, sort, a.Holder, false, 0) })
	for id, n := range hands {
		a.Holders = append(a.Holders, choice{Label: names[id], Value: formatID(id), Count: n, On: id == a.Holder, Address: address(a.Show, a.Rating, a.Sort, id, false, 0)})
	}
	slices.SortFunc(a.Holders, func(x, y choice) int {
		return cmp.Or(cmp.Compare(y.Count, x.Count), cmp.Compare(x.Label, y.Label))
	})
	if at := slices.IndexFunc(a.Holders, func(h choice) bool { return h.On }); at >= shownHands {
		a.Holders[shownHands-1] = a.Holders[at]
	}
	a.Holders = a.Holders[:min(len(a.Holders), shownHands)]
	if i, ok := v.owner[a.Holder]; ok {
		a.HeldBy = v.entities[i].Name
	}
	a.Holders = append([]choice{{Label: "anybody", On: a.Holder == 0, Address: address(a.Show, a.Rating, a.Sort, 0, false, 0)}}, a.Holders...)
	v.Armory = a
	return nil
}

// item returns the window of an item.
func (v *view) item(i int) itemView {
	s := v.state(i)
	item := itemView{rowView: v.row(i), rank: -1}
	sheet := sheetOf("item", s.Stats)
	if sheet.Rating != nil {
		item.Rating = sheet.Rating.Value.Value
		item.Tint = ratingOf(item.Rating)
		if item.Tint != "" {
			item.rank = len(ratings) - slices.Index(ratings, item.Tint)
		} else {
			item.rank = 0
		}
	}
	rank := func(stat fold.Stat) int { return slices.Index(telling, plain(stat.Attribute)) }
	for _, stat := range sheet.Rest {
		if stat.About.Name == "" && !stat.Value.Effect && rank(stat) >= 0 && len([]rune(stat.Value.Value)) <= 24 {
			item.Values = append(item.Values, stat)
		}
	}
	// A share says little without what it is a share of.
	share := func(stat fold.Stat) int { return strings.Count(stat.Value.Value, "%") }
	slices.SortStableFunc(item.Values, func(x, y fold.Stat) int {
		return cmp.Or(cmp.Compare(min(1, share(x)), min(1, share(y))), cmp.Compare(rank(x), rank(y)))
	})
	item.Values = item.Values[:min(len(item.Values), windowValues)]
	if len(s.Does) > 0 {
		item.Does = s.Does[0].Summary
	}
	if l, ok := latest(s.HeldBy, "item"); ok {
		item.Holder, item.HolderClaim = v.Link(l.To), l.Claim
	}
	for _, g := range s.HeldBy {
		if g.Type != "item" {
			continue
		}
		item.Others = len(g.Links) - 1
		for _, l := range g.Links {
			if l.To.Entity >= 0 {
				item.held = append(item.held, v.entities[l.To.Entity].Mentions[0])
			}
		}
	}
	for _, g := range s.HadBy {
		if g.Type != "item" {
			continue
		}
		for _, l := range g.Links {
			if len(item.Before) < 2 && l.Ended != "" {
				item.Before = append(item.Before, v.Link(l.To))
			}
		}
	}
	return item
}
