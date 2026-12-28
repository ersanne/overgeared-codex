package companion

import (
	"strings"
	"testing"

	"overgeared-codex/internal/codex"
	"overgeared-codex/internal/novel"
)

func TestStated(t *testing.T) {
	values := func(texts ...string) []novel.Value {
		var all []novel.Value
		for i := 0; i < len(texts); i += 2 {
			all = append(all, novel.Value{Attribute: texts[i], Value: texts[i+1]})
		}
		return all
	}
	osric, maren := refView{Text: "Osric", ID: 1}, refView{Text: "Maren", ID: 2}
	for want, e := range map[string]novel.Event{
		"Osric beats Maren":           {Type: "combat", Values: values("outcome", "won")},
		"Osric loses to Maren":        {Type: "combat", Values: values("outcome", "lost")},
		"Osric fights Maren":          {Type: "combat", Values: values("outcome", "unresolved")},
		"Osric is weaker than Maren":  {Type: "comparison", Label: "weaker"},
		"Osric: now member of Maren":  {Type: "affiliation", Label: "member", Change: "gains"},
		"Osric: once member of Maren": {Type: "affiliation", Label: "member", Change: "has", Time: "past"},
		"Osric loses the title Maren": {Type: "title", Change: "loses"},
		"Osric had Maren":             {Type: "item", Change: "has", Time: "past"},
		"Osric has Maren: damage 5":   {Type: "skill", Values: values("damage", "5")},
		"Osric and Maren: affinity 9": {Type: "stat", Values: values("affinity", "9")},
		"Osric waves.":                {Type: "stat", Summary: "Osric waves."},
	} {
		var got strings.Builder
		ids := 0
		for _, s := range said(codex.Event{Event: e}, osric, maren) {
			got.WriteString(s.Text)
			if s.ID != 0 {
				ids++
			}
		}
		if got.String() != want || ids == 0 {
			t.Errorf("got %q with %d links, want %q", got.String(), ids, want)
		}
	}
	status := said(codex.Event{Event: novel.Event{Type: "status", Label: "asleep"}}, osric, refView{})
	if len(status) != 2 || status[1].Text != ": asleep" {
		t.Errorf("got %+v", status)
	}
	if got := worded(values("a", "1", "b", "2", "c", "3", "d", "4", "e", "5", "f", "6")); got != "a 1, b 2, c 3, d 4, 2 more" {
		t.Errorf("got %q", got)
	}
}
