package companion

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"overgeared-codex/internal/novel"
)

func labels(parts []choice) string {
	var all []string
	for _, p := range parts {
		if p.On {
			p.Label = "[" + p.Label + "]"
		}
		all = append(all, p.Label)
	}
	return strings.Join(all, " ")
}

func TestAnEntityShowsItsOverviewFirst(t *testing.T) {
	web := serveSaga(t)
	osric := web + find(t, web, "3", "Osric")
	page := after(t, get(t, osric, 200), "<h1")
	contains(t, page, `<p class="intro">`, "leader of", ">Lanterns</a>", "<dt>Fights</dt>", "Osric is revived.", "?show=life", "?show=has")
	lacks(t, page, `id="life"`, `id="now"`, `aria-label="Ties of Osric"`)

	// A part that the chapters have nothing for gives way to the overview.
	for _, unknown := range []string{"?show=nothing", "?show=values"} {
		contains(t, get(t, web+find(t, web, "3", "Harl")+unknown, 200), `<section id="events"`)
	}
	lacks(t, get(t, web+find(t, web, "3", "Harl"), 200), "?show=values")

	lanterns := after(t, get(t, web+find(t, web, "3", "Lanterns"), 200), "<h1")
	inOrder(t, lanterns, "<dt>Led by</dt>", ">Osric</a>", "<dt>Highest level</dt>", `<span class="label">9</span>`)
	contains(t, lanterns, `<p class="standing-label">People</p>`, `<p class="standing-value">2</p>`)
}

func TestPartsOfAnEntity(t *testing.T) {
	v := loaded(t, saga())
	e := &entityView{rowView: rowView{Entity: v.entities[entityNamed(t, v, "Osric")], Events: fewEvents + 1}, Folds: []foldView{{}}}
	if parts, shown := v.partsOf(e, "has"); shown != "has" || labels(parts) != "Overview [Belongings] Events" {
		t.Errorf("got %s and %q", labels(parts), shown)
	}
	e.Events, e.Folds = fewEvents, nil
	if parts, shown := v.partsOf(e, "events"); shown != "" || labels(parts) != "[Overview]" {
		t.Errorf("got %s and %q", labels(parts), shown)
	}
}

// Many events of one type leave room for the others.
func TestNewsMixesTheTypes(t *testing.T) {
	var events []novel.CheckedEvent
	events = append(events, level("Osric", "5", "Osric reaches 5."), binds("item", "Osric", "Salt Cloak", "gains", ""))
	for i := range 8 {
		events = append(events, binds("skill", "Osric", fmt.Sprintf("Step %d", i), "gains", ""))
	}
	boast := level("Osric", "90", "Osric boasts.")
	boast.Source = "speech"
	v := loaded(t, []novel.Extraction{chapter(1, append(events, boast)...)})
	of := map[string]int{}
	news := v.news(entityNamed(t, v, "Osric"), v.entries())
	for _, e := range news {
		of[e.Type]++
	}
	if len(news) != shownNews || of["stat"] != 1 || of["item"] != 1 || of["skill"] != 3 {
		t.Errorf("got %v in %d", of, len(news))
	}
	if !slices.IsSortedFunc(news, func(x, y eventView) int { return int(y.ID - x.ID) }) {
		t.Error("the latest is not first")
	}
}

func TestFoldsOpenWhileTheyAreShort(t *testing.T) {
	folds := func(items int) []foldView {
		events := []novel.CheckedEvent{binds("skill", "Osric", "Tide Step", "has", "")}
		for i := range items {
			events = append(events, binds("item", "Osric", fmt.Sprintf("Ring %02d", i), "has", ""))
		}
		events = append(events, binds("title", "Osric", "Warden", "gains", ""), binds("title", "Osric", "Warden", "loses", ""))
		v := loaded(t, []novel.Extraction{chapter(1, events...)})
		i := entityNamed(t, v, "Osric")
		return v.folds(&entityView{rowView: rowView{Entity: v.entities[i]}, State: v.state(i)})
	}
	short, long := folds(2), folds(openLinks)
	if len(short) != 3 || !short[0].Open || short[len(short)-1].Name != "No longer" || short[len(short)-1].Lead != "Titles" {
		t.Errorf("got %+v", short)
	}
	for _, f := range long {
		if f.Open {
			t.Errorf("%s stands open", f.Name)
		}
		if f.Name == "Items" && (f.Count != openLinks || strings.Count(f.Lead, ",") != leadNames-1) {
			t.Errorf("got %d items, led by %q", f.Count, f.Lead)
		}
	}
}

func TestAChapterStartsWithWhatItChanged(t *testing.T) {
	web := serveSaga(t)
	page := after(t, get(t, web+"/4/chapters/2", 200), "<h1")
	inOrder(t, page, "What changed", "is dead.", "Fights", "beats", "Named here", "Every event")
	lacks(t, page, `<details class="fold" open>`, "Quillon")
	contains(t, get(t, web+"/4/chapters/3", 200), "Osric</a> is revived.")
}

func TestFightsBetweenTwo(t *testing.T) {
	v := loaded(t, saga())
	id := func(name string) int64 { return v.row(entityNamed(t, v, name)).ID }
	osric, pell, quillon := id("Osric"), id("Pell"), id("Quillon")
	if got := v.boutsBetween(osric, pell); got == nil || *got != (boutsBetween{B: 1}) {
		t.Errorf("got %+v", got)
	}
	if got := v.boutsBetween(pell, osric); got == nil || *got != (boutsBetween{A: 1}) {
		t.Errorf("got %+v", got)
	}
	if got := v.boutsBetween(pell, quillon); got != nil {
		t.Errorf("got %+v for two who never met", got)
	}
}
