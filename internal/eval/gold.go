package eval

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"overgeared-codex/internal/corpus"
	"overgeared-codex/internal/jsonfile"
	"overgeared-codex/internal/textmatch"
)

// Gold is the answer key of one chapter: the items a person has judged.
type Gold struct {
	Chapter int `json:"chapter"`
	// TextID identifies the chapter text that the positions of values
	// refer to.
	TextID string `json:"text_id"`
	// Judge names the model whose verdicts the key holds, if it holds any.
	Judge     string     `json:"judge,omitempty"`
	Judgments []Judgment `json:"judgments"`

	// Derived from Judgments, and built again after a change.
	groups map[string]string // name -> representative name of its entity
	byKey  map[string]int    // key -> index in Judgments
	placed places            // the values that have a place in the chapter
}

// Where a verdict comes from.
const (
	ByPerson = ""         // a person judged a claim of a run
	ByCode   = "auto"     // the chapter text decided a name
	Added    = "added"    // a person entered the item, or agreed to a proposed one
	ByModel  = "model"    // a model judged the item, and no person has since
	Proposed = "proposed" // a model says that every run missed the item
	Implied  = "implied"  // other alias judgments put the two names in one entity
)

// Judgment is an item with its verdict.
type Judgment struct {
	Item
	// Verdict is Right or Wrong. It is empty while only a model has
	// looked at the item and left it to a person: when the model was
	// unsure, and for an item it proposed.
	Verdict string `json:"verdict"`
	// Source says where the verdict comes from.
	Source string `json:"source,omitempty"`
	// WrongAttributes lists the attributes that runs gave a right value
	// and that do not fit it. A claim with one of them is wrong.
	WrongAttributes []string `json:"wrong_attributes,omitempty"`
	// Model is what a model said about the item: Right, Wrong or Unsure.
	// It stays when a person decides, so that the two can be compared.
	Model string `json:"model,omitempty"`
	// Note is the reason the model gave.
	Note string `json:"note,omitempty"`
	// Check marks a right verdict of a model that was drawn for a person
	// to check, as a sample of the ones that nobody looks at.
	Check bool `json:"check,omitempty"`
}

// Pending reports whether a person still has to look at the item: it has
// no verdict, or a verdict of a model that goes against a run or was drawn
// for a check.
func (j Judgment) Pending() bool {
	if j.Verdict == "" {
		return true
	}
	return j.Source == ByModel && (j.Verdict == Wrong || len(j.WrongAttributes) > 0 || j.Check)
}

// Load reads the answer key of a chapter from dir. A chapter without a
// file has an empty key.
func Load(dir string, chapter int, text textmatch.Text) (*Gold, error) {
	g := &Gold{}
	err := jsonfile.Read(corpus.Path(dir, chapter), g)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return &Gold{Chapter: chapter, TextID: textID(text)}, nil
	case err != nil:
		return nil, err
	case g.TextID != textID(text):
		return nil, fmt.Errorf("the text of chapter %d changed since its answer key was made, so the positions in %s no longer fit",
			chapter, corpus.Path(dir, chapter))
	}
	g.tidy()
	return g, nil
}

// Save writes the answer key into dir.
func (g *Gold) Save(dir string) error {
	return jsonfile.Write(corpus.Path(dir, g.Chapter), g)
}

func textID(text textmatch.Text) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(text.Norm)))[:12]
}

// Set records the verdict on an item, replacing an earlier one. An empty
// verdict removes the judgment.
func (g *Gold) Set(it Item, verdict, source string) {
	i, judged := g.index()[g.key(it)]
	switch {
	case verdict == "" && judged:
		g.Judgments = slices.Delete(g.Judgments, i, i+1)
	case verdict == "":
		return
	case judged:
		g.Judgments[i].Verdict, g.Judgments[i].Source = verdict, source
	default:
		g.Judgments = append(g.Judgments, Judgment{Item: it, Verdict: verdict, Source: source})
	}
	g.reset()
	g.tidy()
}

// reset drops what is derived from Judgments.
func (g *Gold) reset() {
	g.groups, g.byKey, g.placed = nil, nil, nil
}

// tidy removes the judgments that another one covers. A value without a
// place gives way to the judged value with a place that it stands for. And
// of two judgments on one claim, which a right alias makes of the claims
// about two names of an entity, the weightier one stays.
func (g *Gold) tidy() {
	var kept []Judgment
	at := map[string]int{}
	for _, j := range g.Judgments {
		key := g.ownKey(j.Item)
		if g.key(j.Item) != key {
			continue
		}
		if i, twice := at[key]; twice {
			kept[i] = merge(kept[i], j)
			continue
		}
		at[key] = len(kept)
		kept = append(kept, j)
	}
	if len(kept) != len(g.Judgments) {
		g.Judgments = kept
		g.reset()
	}
}

// merge returns the weightier of two judgments on one claim, the first if
// they weigh the same. It keeps what the other knows and it does not: the
// wrong attributes, what a model said, and the draw for a check.
func merge(a, b Judgment) Judgment {
	weight := func(j Judgment) int {
		switch {
		case j.Verdict == "":
			return 0
		case j.Source == ByCode:
			return 1
		case j.Source == ByModel:
			return 2
		}
		return 3 // a person decided
	}
	if weight(b) > weight(a) {
		a, b = b, a
	}
	for _, attribute := range b.WrongAttributes {
		if !slices.Contains(a.WrongAttributes, attribute) {
			a.WrongAttributes = append(a.WrongAttributes, attribute)
		}
	}
	if a.Model == "" {
		a.Model, a.Note = b.Model, b.Note
	}
	if a.Source == ByModel && a.Verdict == Right && b.Source == ByModel {
		a.Check = a.Check || b.Check
	}
	return a
}

// SetAttribute records whether attribute is a wrong name for what the
// value of a judged item measures.
func (g *Gold) SetAttribute(it Item, attribute string, wrong bool) {
	i, judged := g.index()[g.key(it)]
	if !judged {
		return
	}
	j := &g.Judgments[i]
	attribute = textmatch.Normalize(attribute)
	at := slices.Index(j.WrongAttributes, attribute)
	switch {
	case wrong && at < 0:
		j.WrongAttributes = append(j.WrongAttributes, attribute)
	case !wrong && at >= 0:
		j.WrongAttributes = slices.Delete(j.WrongAttributes, at, at+1)
	}
}

// Judgment returns the judgment that covers an item, and false if there is
// none.
func (g *Gold) Judgment(it Item) (Judgment, bool) {
	i, ok := g.index()[g.key(it)]
	if !ok {
		return Judgment{}, false
	}
	return g.Judgments[i], true
}

// Verdict returns the verdict on an item as a run claimed it, or "" if it
// is not judged. Two names count as aliases without a judgment of their own
// when other judgments already put them in one entity.
func (g *Gold) Verdict(it Item) string {
	if j, ok := g.Judgment(it); ok && j.Verdict != "" {
		if j.Verdict == Right && slices.Contains(j.WrongAttributes, textmatch.Normalize(it.Attribute)) {
			return Wrong
		}
		return j.Verdict
	}
	if it.Kind == Alias && g.canon(it.Subject) == g.canon(it.Object) {
		return Right
	}
	return ""
}

// JudgeNames gives every name among the claims that has no verdict the
// one that the chapter decides, and reports whether it added any. A name is
// right when the chapter holds it as written and wrong otherwise, which
// needs no person, and the answer key needs the names to know which ones a
// run missed. The reviewer can still overrule a verdict.
func (g *Gold) JudgeNames(claims []Claim, text textmatch.Text) bool {
	added := false
	for _, c := range claims {
		if c.Kind == Name && g.Verdict(c.Item) == "" {
			g.Set(c.Item, nameVerdict(c.Subject, text), ByCode)
			added = true
		}
	}
	return added
}

func nameVerdict(name string, text textmatch.Text) string {
	if text.Contains(name) {
		return Right
	}
	return Wrong
}

// index returns the judgments by key.
func (g *Gold) index() map[string]int {
	if g.byKey == nil {
		byKey := make(map[string]int, len(g.Judgments))
		for i, j := range g.Judgments {
			byKey[g.ownKey(j.Item)] = i
		}
		g.byKey = byKey
	}
	return g.byKey
}

// canon returns the name that stands for the entity of name: the first, in
// alphabetical order, of the names that right alias judgments tie to it.
func (g *Gold) canon(name string) string {
	if g.groups == nil {
		g.groups = map[string]string{}
		for _, members := range g.entities() {
			for _, m := range members {
				g.groups[m] = members[0]
			}
		}
	}
	name = textmatch.Normalize(name)
	if canon, ok := g.groups[name]; ok {
		return canon
	}
	return name
}

// entities returns the groups of names that right alias judgments tie
// together, each sorted.
func (g *Gold) entities() [][]string {
	sets := newSets()
	for _, j := range g.Judgments {
		if j.Kind == Alias && j.Verdict == Right {
			sets.union(textmatch.Normalize(j.Subject), textmatch.Normalize(j.Object))
		}
	}
	return sets.all()
}

// key identifies the claim that an item makes. Items with the same key are
// the same claim, in whichever words a run made it.
//
// A run may quote too little for its value: the quote ends before the
// number, so the value has no place in the chapter. Such a value stands for
// the judged value that has a place and the same subject, attribute, value,
// change and time, if there is exactly one.
func (g *Gold) key(it Item) string {
	if it.Kind == Value && it.Len == 0 {
		if g.placed == nil {
			g.placed = places{}
			for _, j := range g.Judgments {
				if j.Kind == Value && j.Len > 0 {
					g.placed.add(g.wording(j.Item), g.ownKey(j.Item))
				}
			}
		}
		if key, ok := g.placed.find(g.wording(it)); ok {
			return key
		}
	}
	return g.ownKey(it)
}

// wording identifies a value by what a run says about it, leaving out
// where the chapter holds it.
func (g *Gold) wording(it Item) string {
	return join(g.canon(it.Subject), textmatch.Normalize(it.Attribute), normalValue(it.Value), it.Change, it.Time)
}

// places maps the wording of each value that has a place in the chapter
// to the key of that value.
type places map[string]string

// add records a value. A wording that two values share finds neither.
func (p places) add(wording, key string) {
	if have, ok := p[wording]; ok && have != key {
		key = ""
	}
	p[wording] = key
}

func (p places) find(wording string) (string, bool) {
	key := p[wording]
	return key, key != ""
}

// ownKey identifies an item by its own fields.
func (g *Gold) ownKey(it Item) string {
	switch it.Kind {
	case Name:
		return join(Name, textmatch.Normalize(it.Subject))
	case Alias:
		a, b := textmatch.Normalize(it.Subject), textmatch.Normalize(it.Object)
		if b < a {
			a, b = b, a
		}
		return join(Alias, a, b)
	case Value:
		// Where the chapter holds the value identifies it. Runs word the
		// attribute and the value differently, so these tell values apart
		// only when the value has no place.
		if it.Len > 0 {
			return join(Value, g.canon(it.Subject), strconv.Itoa(it.At), it.Change, it.Time)
		}
		return join(Value, "-", g.wording(it))
	default:
		subject, object, outcome := g.canon(it.Subject), g.canon(it.Object), textmatch.Normalize(it.Value)
		if it.Type == "combat" {
			// "A lost to B" and "B won against A" are one claim, and a
			// draw has no order.
			switch {
			case outcome == "lost":
				subject, object, outcome = object, subject, "won"
			case outcome != "won" && object < subject:
				subject, object = object, subject
			}
		}
		return join(Link, it.Type, subject, object, outcome, it.Time)
	}
}

func join(parts ...string) string {
	return strings.Join(parts, "\x00")
}

var thousands = regexp.MustCompile(`(\d),(\d)`)

// normalValue removes spacing and thousands separators from a value.
func normalValue(v string) string {
	v = strings.ReplaceAll(textmatch.Normalize(v), " ", "")
	for thousands.MatchString(v) {
		v = thousands.ReplaceAllString(v, "$1$2")
	}
	return v
}

// sets groups strings that were united with each other.
type sets struct {
	parent map[string]string
}

func newSets() *sets {
	return &sets{parent: map[string]string{}}
}

func (s *sets) find(a string) string {
	p, ok := s.parent[a]
	if !ok {
		s.parent[a] = a
		return a
	}
	if p == a {
		return a
	}
	root := s.find(p)
	s.parent[a] = root
	return root
}

func (s *sets) union(a, b string) {
	s.parent[s.find(a)] = s.find(b)
}

// all returns the groups, each sorted, in the order of their first member.
func (s *sets) all() [][]string {
	byRoot := map[string][]string{}
	for member := range s.parent {
		root := s.find(member)
		byRoot[root] = append(byRoot[root], member)
	}
	groups := make([][]string, 0, len(byRoot))
	for _, members := range byRoot {
		slices.Sort(members)
		groups = append(groups, members)
	}
	slices.SortFunc(groups, func(a, b []string) int { return strings.Compare(a[0], b[0]) })
	return groups
}
