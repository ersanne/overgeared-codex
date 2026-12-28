package companion

import (
	"fmt"
	"slices"
	"testing"

	"overgeared-codex/internal/names"
	"overgeared-codex/internal/novel"
)

func TestHands(t *testing.T) {
	link := func(who, change string) novel.CheckedEvent {
		e := event("item", who, "Tin Lantern", who+" "+change+" it.")
		e.Change = change
		return e
	}
	claim := link("Pell", "has")
	claim.Source = "speech"
	past := link("Pell", "gains")
	past.Time = "past"
	tests := map[string]struct {
		chapters [][]novel.CheckedEvent
		want     string
		now      string
	}{
		"handed over": {[][]novel.CheckedEvent{{link("Osric", "gains")}, {link("Osric", "loses"), link("Pell", "gains")}, {link("Osric", "loses"), link("Pell", "has")}},
			"Osric 1-2 Pell 2-0 ", "Pell"},
		"lost and found": {[][]novel.CheckedEvent{{link("Osric", "has")}, {link("Osric", "loses")}, {}, {link("Pell", "gains")}},
			"Osric 1-2 Pell 4-0 ", "Pell"},
		"gained and lost at once": {[][]novel.CheckedEvent{{link("Osric", "has")}, {link("Pell", "gains"), link("Pell", "loses")}, {link("Pell", "has")}},
			"Osric 1-2 Pell 3-0 ", "Pell"},
		"seen with another once":  {[][]novel.CheckedEvent{{link("Osric", "gains")}, {link("Pell", "has")}, {link("Osric", "has")}}, "", ""},
		"seen with another twice": {[][]novel.CheckedEvent{{link("Osric", "gains")}, {link("Pell", "has")}, {link("Pell", "has")}}, "Osric 1-2 Pell 2-0 ", "Pell"},
		"with both":               {[][]novel.CheckedEvent{{link("Osric", "gains")}, {link("Osric", "has"), link("Pell", "has")}, {link("Pell", "has"), link("Osric", "has")}}, "", ""},
		"a claim and a look back": {[][]novel.CheckedEvent{{link("Osric", "gains")}, {claim}, {past}}, "", ""},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			var chapters []novel.Extraction
			for i, events := range tt.chapters {
				chapters = append(chapters, chapter(i+1, events...))
			}
			v := loaded(t, chapters)
			i := slices.IndexFunc(v.entities, func(e names.Entity) bool { return e.Name == "Tin Lantern" })
			h := v.hands(i)
			got, now := "", ""
			if h != nil {
				now = h.Now.Text
				for _, s := range h.Stays {
					got += fmt.Sprintf("%s %d-%d ", s.Text, s.From, s.To)
				}
			}
			if got != tt.want || now != tt.now {
				t.Errorf("got %q with %q, want %q with %q", got, now, tt.want, tt.now)
			}
			// Many can have ore at once.
			v.entities[i].Sort = "material"
			if v.hands(i) != nil {
				t.Error("a material has a way from hand to hand")
			}
		})
	}
}
