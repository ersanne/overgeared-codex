package companion

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"overgeared-codex/internal/names"
)

// placesView is the page of the places, as a tree by what each lies in.
type placesView struct {
	Total int
	// Tree are the outermost ones that something lies in, and Loose the places
	// that stand alone because nothing is said of where they lie. Both have
	// those of the most chapters first.
	Tree, Loose []*placeNode
	// Picked is the one shown beside the tree. Opened is true if the address
	// names it, and Back leads to the tree without it.
	Picked *entityView
	Opened bool
	Back   string
}

// placeNode is a line of the tree with what lies in it. It can be a faction,
// because the chapters call countries places or factions.
type placeNode struct {
	rowView
	// Says is what the line says below the name.
	Says    string
	Fate    fateView
	Inside  []*placeNode
	Address string
	On      bool
	// Open is true if the page shows what lies in it from the start.
	Open bool
}

func (s *Server) places(v *view, r *http.Request) error {
	page := pageAt(v.Upto, "/places")
	p := &placesView{Back: page}
	of := v.picked(r.FormValue("of"))

	inside := map[int][]int{}
	for i := range v.entities {
		if to, ok := v.laid[i]; ok {
			inside[to] = append(inside[to], i)
		}
	}
	var picked *placeNode
	// add returns the node of an entity, and whether it holds the picked one.
	var add func(i int) (*placeNode, bool)
	add = func(i int) (*placeNode, bool) {
		p.Total++
		n := &placeNode{rowView: v.row(i), Fate: v.fate(i)}
		n.Address = withQuery(page, url.Values{"of": {formatID(n.ID)}})
		n.Says = v.saysOfPlace(i, n.Fate, -1)
		found := n.ID == of
		if found {
			picked, p.Opened = n, true
		}
		for _, j := range inside[i] {
			child, holds := add(j)
			n.Inside = append(n.Inside, child)
			n.Open = n.Open || holds
			found = found || holds
		}
		return n, found
	}
	for i, e := range v.entities {
		if _, ok := v.laid[i]; ok || e.Kind != "place" && len(inside[i]) == 0 {
			continue
		}
		n, _ := add(i)
		if len(n.Inside) == 0 {
			p.Loose = append(p.Loose, n)
			continue
		}
		n.Open = true
		p.Tree = append(p.Tree, n)
	}
	if picked == nil {
		for _, group := range [][]*placeNode{p.Tree, p.Loose} {
			if picked == nil && len(group) > 0 {
				picked = group[0]
			}
		}
	}
	if picked != nil {
		picked.On = true
		p.Picked = v.brief(v.owner[picked.ID])
	}
	v.Places = p
	return nil
}

// saysOfPlace returns what a line says about a place: its sort, its country or
// whatever else it belongs to, and its end. It leaves out the entity on, whose
// page the line stands on.
func (v *view) saysOfPlace(i int, fate fateView, on int) string {
	var says []string
	if sort := v.entities[i].Sort; sort != "" && sort != "other" {
		says = append(says, sort)
	}
	if to, ok := v.countryOf(i); ok && to != on {
		says = append(says, "belongs to "+v.entities[to].Name)
	}
	if fate.Gone() {
		says = append(says, fate.Word+" "+fate.When()+" ch. "+strconv.Itoa(fate.Dead))
	}
	return strings.Join(says, ", ")
}

// countryOf returns the nearest country that an entity belongs to, or else what
// it belongs to directly.
func (v *view) countryOf(i int) (int, bool) {
	wholes := names.Around(v.whole, i)
	for _, to := range wholes {
		if v.entities[to].Sort == "country" {
			return to, true
		}
	}
	if len(wholes) == 0 {
		return 0, false
	}
	return wholes[0], true
}
