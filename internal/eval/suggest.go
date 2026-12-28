package eval

import (
	"errors"
	"fmt"
	"hash/fnv"
	"slices"
	"strings"

	"overgeared-codex/internal/textmatch"
)

// Suggestions is a file of what a model says about the items of chapters:
// its verdicts on what runs claim, and the items it finds that no run
// claimed.
type Suggestions struct {
	// Judge names the model.
	Judge    string               `json:"judge"`
	Chapters []ChapterSuggestions `json:"chapters"`
}

// ChapterSuggestions holds the suggestions for one chapter.
type ChapterSuggestions struct {
	Chapter  int          `json:"chapter"`
	Verdicts []Suggestion `json:"verdicts"`
}

// Suggestion is what a model says about one item.
type Suggestion struct {
	Item Item `json:"item"`
	// Verdict is Right, Wrong or Unsure.
	Verdict string `json:"verdict"`
	// Note says why, in the model's own words.
	Note string `json:"note,omitempty"`
	// WrongAttributes lists the wordings that misname what a right value
	// measures.
	WrongAttributes []string `json:"wrong_attributes,omitempty"`
	// Missed marks an item that no run claimed.
	Missed bool `json:"missed,omitempty"`
	// Quote is a passage of the chapter that holds a missed value. It
	// stands in for the place of the value.
	Quote string `json:"quote,omitempty"`
}

// Applied counts what Apply did with the suggestions for a chapter.
type Applied struct {
	Right, Wrong, Unsure int
	// Proposed counts the missed items that now wait for a person.
	Proposed int
	// Kept counts the items on which a person's or the chapter's verdict
	// stays. The key remembers what the model said about them.
	Kept int
}

// One in this many right verdicts of a model is drawn for a person to
// check.
const sampleEvery = 8

// Apply records the suggestions of a model in the answer key. They never
// replace the verdict of a person. A verdict that the chapter text gave a
// name gives way only when the model says that the name names nothing. If a
// suggestion is not valid, Apply changes nothing and says which one.
func (g *Gold) Apply(judge string, suggestions []Suggestion, text textmatch.Text) (Applied, error) {
	ready := make([]Suggestion, len(suggestions))
	for i, s := range suggestions {
		var err error
		if ready[i], err = s.prepare(text); err != nil {
			return Applied{}, fmt.Errorf("chapter %d, verdict %d: %w", g.Chapter, i+1, err)
		}
	}

	var done Applied
	for _, s := range ready {
		verdict, source := s.Verdict, ByModel
		switch {
		case s.Missed:
			verdict, source = "", Proposed
		case verdict == Unsure:
			verdict = ""
		}
		wrong := make([]string, len(s.WrongAttributes))
		for i, attribute := range s.WrongAttributes {
			wrong[i] = textmatch.Normalize(attribute)
		}

		i, judged := g.index()[g.key(s.Item)]
		if !judged {
			g.Judgments = append(g.Judgments, Judgment{Item: s.Item})
			i = len(g.Judgments) - 1
		}
		j := &g.Judgments[i]
		if judged && s.Missed && j.Source != Proposed {
			// The item is not missed: it has a verdict already.
			done.Kept++
			continue
		}
		j.Model, j.Note = s.Verdict, s.Note
		namesNothing := j.Source == ByCode && j.Verdict == Right && s.Verdict == Wrong && !s.Missed
		if judged && j.Source != ByModel && j.Source != Proposed && !namesNothing {
			done.Kept++
			continue
		}
		j.Verdict, j.Source, j.WrongAttributes = verdict, source, wrong
		j.Check = verdict == Right && sampled(g.ownKey(j.Item))
		switch {
		case s.Missed:
			done.Proposed++
		case s.Verdict == Right:
			done.Right++
		case s.Verdict == Wrong:
			done.Wrong++
		default:
			done.Unsure++
		}
		g.reset()
	}
	g.Judge = judge
	g.tidy()
	return done, nil
}

// sampled draws the same keys every time, so that applying a file again
// does not move the sample.
func sampled(key string) bool {
	h := fnv.New32a()
	h.Write([]byte(key))
	return h.Sum32()%sampleEvery == 0
}

// prepare checks a suggestion against the chapter and gives a missed value
// its place.
func (s Suggestion) prepare(text textmatch.Text) (Suggestion, error) {
	if !slices.Contains([]string{Right, Wrong, Unsure}, s.Verdict) {
		return s, fmt.Errorf("the verdict is %q, want right, wrong or unsure", s.Verdict)
	}
	it := &s.Item
	it.Subject, it.Object = strings.TrimSpace(it.Subject), strings.TrimSpace(it.Object)
	if it.Subject == "" {
		return s, errors.New("the item has no subject")
	}
	switch it.Kind {
	case Name:
	case Alias:
		if it.Object == "" || textmatch.Normalize(it.Object) == textmatch.Normalize(it.Subject) {
			return s, errors.New("an alias needs two different names")
		}
	case Link:
		if !slices.Contains(LinkTypes, it.Type) || it.Object == "" || !slices.Contains(Times, it.Time) {
			return s, errors.New("a link needs a type, an object and a time")
		}
		if it.Type == "combat" && !slices.Contains(Outcomes, it.Value) {
			return s, errors.New("a fight needs an outcome")
		}
	case Value:
		if it.Attribute == "" || it.Value == "" || !slices.Contains(Changes, it.Change) || !slices.Contains(Times, it.Time) {
			return s, errors.New("a value needs an attribute, the value, a kind of change and a time")
		}
		if it.At < 0 || it.Len < 0 || it.At+it.Len > len(text.Norm) {
			return s, errors.New("the place of the value is outside the chapter")
		}
	default:
		return s, fmt.Errorf("the kind of item is %q", it.Kind)
	}
	if !s.Missed {
		return s, nil
	}

	if s.Verdict != Right {
		return s, errors.New("a missed item is one the model holds to be right")
	}
	// A run can be wrong about what the chapter holds. An item that is
	// proposed as missed must be in it.
	names := []string{it.Subject}
	if it.Kind == Alias || it.Kind == Link {
		names = append(names, it.Object)
	}
	for _, name := range names {
		if textmatch.Normalize(name) != narrator && !text.Contains(name) {
			return s, errors.New("the chapter does not hold a name of the missed item as written")
		}
	}
	if it.Kind == Value && it.Len == 0 {
		span, ok := locateValue(text, text.Locate(s.Quote), it.Attribute, it.Value)
		if !ok {
			return s, errors.New("the quote of the missed value is not in the chapter, or does not hold the value")
		}
		it.At, it.Len = Anchor(text, span)
	}
	return s, nil
}

// Tally counts the verdicts of an answer key by where they come from.
type Tally struct {
	Right, Wrong int
	// Person, Model and Code split Right and Wrong by who gave the verdict.
	Person, Model, Code int
	// Waiting counts the items that a model left to a person: those it
	// was unsure about and those it proposed.
	Waiting int
	// Checked counts the verdicts of a model that a person has decided on,
	// and Overruled those among them that the person decided differently.
	Checked, Overruled int
	// The same for the verdicts drawn as a sample, with their number.
	Sampled, SampleChecked, SampleOverruled int
}

// Add adds the counts of o to t.
func (t *Tally) Add(o Tally) {
	t.Right += o.Right
	t.Wrong += o.Wrong
	t.Person += o.Person
	t.Model += o.Model
	t.Code += o.Code
	t.Waiting += o.Waiting
	t.Checked += o.Checked
	t.Overruled += o.Overruled
	t.Sampled += o.Sampled
	t.SampleChecked += o.SampleChecked
	t.SampleOverruled += o.SampleOverruled
}

// Tally counts the verdicts of the key.
func (g *Gold) Tally() Tally {
	var t Tally
	for _, j := range g.Judgments {
		switch {
		case j.Verdict == "":
			t.Waiting++
			continue
		case j.Verdict == Right:
			t.Right++
		default:
			t.Wrong++
		}
		switch j.Source {
		case ByModel:
			t.Model++
		case ByCode:
			t.Code++
		default:
			t.Person++
		}
		if j.Check {
			t.Sampled++
		}
		if j.Source == ByModel || j.Source == ByCode || (j.Model != Right && j.Model != Wrong) {
			continue
		}
		t.Checked++
		if j.Verdict != j.Model {
			t.Overruled++
		}
		if j.Check {
			t.SampleChecked++
			if j.Verdict != j.Model {
				t.SampleOverruled++
			}
		}
	}
	return t
}
