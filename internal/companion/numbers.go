package companion

import (
	"cmp"
	"encoding/json"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"overgeared-codex/internal/codex"
)

const (
	// numbersMost is how many entities the list of the most tied ones holds.
	numbersMost = 14
	// awayChapters is the least number of chapters that name somebody whose
	// absence counts. Whoever is named twice by chance was never there.
	awayChapters = 5
)

// numbersView is the page that counts what the chapters say.
type numbersView struct {
	// Names, Ties, Statements and Fights are the counts on the first screen.
	// Ties are the pairs of entities that a statement links.
	Names, Ties, Statements, Fights int
	// Said and Named show how many statements and how many new names the
	// chapters have.
	Said, Named paceView
	Kinds       []tallyView
	Types       []tallyView
	Sources     []tallyView
	Most        []tallyView
	Records     []extremeView
	// Sparks are the kinds as the drawing of the ties groups them.
	Sparks []sparkKind
}

// paceView is a column for every stretch of chapters.
type paceView struct {
	Width, Size int
	// Most is the number that the highest column stands for.
	Most    string
	Columns []paceColumn
}

type paceColumn struct {
	X           int
	Top, Height float64
	// Heat is the step of the column on the scale of the land, from 0 for the
	// lowest to 5.
	Heat int
	// Mean is per chapter with results, and Peak the chapter with the most.
	From, To, Peak int
	Mean           string
}

// tallyView is a count with its share of the largest one in its list, in
// percent.
type tallyView struct {
	refView
	Kind    string
	Count   int
	Share   float64
	Address string
	// Start is where the part begins in a bar that holds the whole list.
	Start float64
}

// extremeView is the one that has the most of something.
type extremeView struct {
	Label string
	Of    []refView
	Count int
	Unit  string
	// From and To are the chapters it is about. Only From is set for a single
	// one, and neither if it is about all of them.
	From, To int
}

// sparkKind is a group of kinds with one colour in the drawing.
type sparkKind struct {
	Class, Label string
	Kinds        []string
}

var sparkKinds = []sparkKind{
	{"character", "Characters", []string{"character"}},
	{"faction", "Factions", []string{"faction"}},
	{"place", "Places", []string{"place"}},
	{"monster", "Monsters", []string{"monster"}},
	{"power", "Skills, classes, titles", []string{"skill", "class", "title"}},
	{"item", "Items", []string{"item"}},
	{"other", "Quests and other", []string{"quest", "other"}},
}

func sparkOf(kind string) int {
	return slices.IndexFunc(sparkKinds, func(s sparkKind) bool { return slices.Contains(s.Kinds, kind) })
}

// typeWords name the types of statements.
var typeWords = map[string]string{
	"affiliation": "Allegiances and bonds", "skill": "Skills", "lore": "Lore", "item": "Items", "stat": "Levels and values", "combat": "Fights",
	"title": "Titles", "status": "States", "comparison": "Comparisons", "class": "Classes", "quest": "Quests",
}

// pairView is a tie between two entities, whatever is said about it.
type pairView struct {
	A, B, Count, First int
}

// pairs returns every two entities that a statement links, in the order of the
// entities. What is in doubt or did not happen links nothing.
func (v *view) pairs() []pairView {
	at := map[[2]int]int{}
	var all []pairView
	add := func(a, b, chapter int) {
		if a == b || isNarrator(v.entities[a]) || isNarrator(v.entities[b]) {
			return
		}
		key := [2]int{min(a, b), max(a, b)}
		i, ok := at[key]
		if !ok {
			i = len(all)
			at[key] = i
			all = append(all, pairView{A: key[0], B: key[1], First: chapter})
		}
		all[i].Count++
		all[i].First = min(all[i].First, chapter)
	}
	link := func(e codex.Event) {
		subject, isSubject := v.owner[e.SubjectID]
		object, isObject := v.owner[e.ObjectID]
		if isSubject && isObject {
			add(subject, object, e.Chapter)
		}
	}
	for _, e := range v.events {
		if e.Time != "hypothetical" && !e.Doubtful() {
			link(e)
		}
	}
	for i := range v.entities {
		for _, e := range v.decided[i] {
			// Both sides hold the event.
			if v.owner[e.SubjectID] == i {
				link(e)
			}
		}
		if whole, ok := v.whole[i]; ok {
			add(i, whole, v.entities[i].Part.From)
		}
		if outer, ok := v.lies[i]; ok {
			add(i, outer, v.entities[i].Lies.From)
		}
	}
	slices.SortFunc(all, func(x, y pairView) int { return cmp.Or(cmp.Compare(x.A, y.A), cmp.Compare(x.B, y.B)) })
	return all
}

func (v *view) refTo(i int) refView {
	return refView{Text: v.entities[i].Name, ID: v.entities[i].Mentions[0]}
}

func (s *Server) numbers(v *view, _ *http.Request) error {
	pairs, entries := v.pairs(), v.entries()
	n := &numbersView{Names: len(v.entities), Ties: len(pairs), Statements: len(v.events), Sparks: sparkKinds}

	said, named := make([]int, v.Upto+1), make([]int, v.Upto+1)
	types, sources := map[string]int{}, map[string]int{}
	for _, e := range v.events {
		said[e.Chapter]++
		types[e.Type]++
		sources[e.Source]++
	}
	kindCounts := map[string]int{}
	for _, e := range v.entities {
		named[e.First]++
		kindCounts[e.Kind]++
	}
	n.Said, n.Named = v.pace(said), v.pace(named)

	for _, kind := range kinds {
		t := tallyView{Kind: kind, Count: kindCounts[kind], Address: withQuery(pageAt(v.Upto, "/entities"), url.Values{"kind": {kind}})}
		switch kind {
		case "character":
			t.Address = pageAt(v.Upto, "/characters")
		case "faction":
			t.Address = pageAt(v.Upto, "/factions")
		case "place":
			t.Address = pageAt(v.Upto, "/places")
		case "item":
			t.Address = pageAt(v.Upto, "/armory")
		}
		n.Kinds = append(n.Kinds, t)
	}
	n.Kinds = ranked(n.Kinds)
	for kind, count := range types {
		n.Types = append(n.Types, tallyView{refView: refView{Text: cmp.Or(typeWords[kind], kind)}, Count: count})
	}
	n.Types = ranked(n.Types)
	start := 0.0
	for _, source := range []struct{ name, text string }{{"narration", "the narrator"}, {"speech", "a character"}, {"system", "the game system"}} {
		if count := sources[source.name]; count > 0 {
			t := tallyView{refView: refView{Text: source.text}, Kind: source.name, Count: count, Share: float64(count) / float64(len(v.events)) * 100, Start: start}
			start += t.Share
			n.Sources = append(n.Sources, t)
		}
	}

	ties := make([]int, len(v.entities))
	for _, p := range pairs {
		ties[p.A]++
		ties[p.B]++
	}
	for i, count := range ties {
		n.Most = append(n.Most, tallyView{refView: v.refTo(i), Kind: v.entities[i].Kind, Count: count})
	}
	n.Most = ranked(n.Most)
	n.Most = n.Most[:min(len(n.Most), numbersMost)]

	for _, e := range entries {
		if e.Fight != nil && !e.Again {
			n.Fights++
		}
	}
	n.Records = v.extremes(said, named, pairs, entries)
	v.Numbers = n
	return nil
}

// ranked sorts the counts, the largest first, and leaves out those of nothing.
func ranked(all []tallyView) []tallyView {
	all = slices.DeleteFunc(all, func(t tallyView) bool { return t.Count == 0 })
	slices.SortStableFunc(all, func(x, y tallyView) int {
		return cmp.Or(cmp.Compare(y.Count, x.Count), cmp.Compare(x.Text, y.Text))
	})
	for i := range all {
		all[i].Share = round(float64(all[i].Count) / float64(all[0].Count) * 100)
	}
	return all
}

// pace draws counts by chapter. A column is the mean of the chapters with
// results, so that a last stretch of a few chapters is no lower for it.
func (v *view) pace(counts []int) paceView {
	size := binSize(v.Upto)
	p := paceView{Width: (v.Upto + size - 1) / size, Size: size}
	means := make([]float64, p.Width)
	most := 0.0
	for x := range means {
		c := paceColumn{X: x, From: x*size + 1, To: min(v.Upto, (x+1)*size)}
		sum, read := 0, 0
		for n := c.From; n <= c.To; n++ {
			if _, ok := slices.BinarySearch(v.numbers, n); ok {
				read++
			}
			sum += counts[n]
			if c.Peak == 0 || counts[n] > counts[c.Peak] {
				c.Peak = n
			}
		}
		if sum == 0 {
			continue
		}
		means[x] = float64(sum) / float64(max(1, read))
		most = max(most, means[x])
		c.Mean = meanText(means[x])
		p.Columns = append(p.Columns, c)
	}
	for i := range p.Columns {
		c := &p.Columns[i]
		share := means[c.X] / most
		c.Height = round(share * 100)
		c.Top = round(100 - c.Height)
		c.Heat = min(5, int(share*6))
	}
	p.Most = meanText(most)
	return p
}

// meanText writes a mean, with a decimal if it is small.
func meanText(mean float64) string {
	if mean < 10 {
		return number(round(mean))
	}
	return strconv.Itoa(int(math.Round(mean)))
}

// extremes returns who or what has the most of something. Of several with the
// same number it is the first.
func (v *view) extremes(said, named []int, pairs []pairView, entries []entryView) []extremeView {
	var all []extremeView
	add := func(e extremeView, least int) {
		if e.Count >= least {
			all = append(all, e)
		}
	}
	fullest := func(counts []int) (chapter int) {
		for n, count := range counts {
			if count > counts[chapter] {
				chapter = n
			}
		}
		return chapter
	}
	full, fresh := fullest(said), fullest(named)

	closest := extremeView{Label: "Named together most", Unit: "statements"}
	for _, p := range pairs {
		if p.Count > closest.Count {
			closest.Count, closest.Of = p.Count, []refView{v.refTo(p.A), v.refTo(p.B)}
		}
	}

	duel := extremeView{Label: "Fought most often", Unit: "fights"}
	fights := map[[2]string]int{}
	for _, e := range entries {
		if e.Fight == nil || e.Again || e.Fight.First.ID == 0 || e.Fight.Second.ID == 0 {
			continue
		}
		one, other := sideKey(e.Fight.First), sideKey(e.Fight.Second)
		key := [2]string{min(one, other), max(one, other)}
		fights[key]++
		if fights[key] > duel.Count {
			duel.Count, duel.Of = fights[key], []refView{e.Fight.First, e.Fight.Second}
		}
	}

	away := extremeView{Label: "Away longest, and back", Unit: "chapters"}
	called := extremeView{Label: "Most names", Unit: "names"}
	hands := extremeView{Label: "Through most hands", Unit: "holders"}
	for i, e := range v.entities {
		if isNarrator(e) {
			continue
		}
		if e.Kind == "character" && e.Chapters >= awayChapters {
			for m := 1; m < len(e.Mentions); m++ {
				from, to := codex.Chapter(e.Mentions[m-1]), codex.Chapter(e.Mentions[m])
				if gap := to - from - 1; gap > away.Count {
					away.Count, away.From, away.To, away.Of = gap, from, to, []refView{v.refTo(i)}
				}
			}
		}
		if count := len(v.row(i).Aliases) + 1; count > called.Count {
			called.Count, called.Of = count, []refView{v.refTo(i)}
		}
		if e.Kind == "item" {
			if h := v.hands(i); h != nil && h.Count > hands.Count {
				hands.Count, hands.Of = h.Count, []refView{v.refTo(i)}
			}
		}
	}

	add(closest, 2)
	add(duel, 2)
	add(away, 2)
	add(called, 2)
	add(hands, 2)
	add(extremeView{Label: "Fullest chapter", Count: said[full], Unit: "statements", From: full}, 1)
	add(extremeView{Label: "Most new names at once", Count: named[fresh], Unit: "names", From: fresh}, 2)
	return all
}

// meshView is what mesh.js draws. Its parts are lists instead of objects,
// because there are thousands of each.
type meshView struct {
	// Nodes hold the ID, the name, the place of the kind in sparkKinds and the
	// first chapter of everything that is tied to something.
	Nodes [][4]any `json:"nodes"`
	// Links hold the places of two nodes, how many statements link them and the
	// first chapter that does.
	Links [][4]int `json:"links"`
}

// mesh answers with the ties between all entities.
func (s *Server) mesh(w http.ResponseWriter, r *http.Request) {
	v, err := s.view(r)
	if err != nil {
		render(w, "", v, err)
		return
	}
	m := meshView{Nodes: [][4]any{}, Links: [][4]int{}}
	at := map[int]int{}
	node := func(i int) int {
		n, ok := at[i]
		if !ok {
			n = len(m.Nodes)
			at[i] = n
			e := v.entities[i]
			m.Nodes = append(m.Nodes, [4]any{strconv.FormatInt(e.Mentions[0], 10), e.Name, sparkOf(e.Kind), e.First})
		}
		return n
	}
	for _, p := range v.pairs() {
		m.Links = append(m.Links, [4]int{node(p.A), node(p.B), p.Count, p.First})
	}
	w.Header().Set("Content-Type", "application/json")
	// An error here means that the reader is gone.
	_ = json.NewEncoder(w).Encode(m)
}
