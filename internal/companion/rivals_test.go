package companion

import (
	"fmt"
	"slices"
	"testing"

	"overgeared-codex/internal/names"
	"overgeared-codex/internal/novel"
)

func compared(subject, label, object string) novel.CheckedEvent {
	e := event("comparison", subject, object, subject+" and "+object+" are measured.")
	e.Label, e.Source = label, "narration"
	return e
}

func bands(row rivalRow) string {
	s := ""
	for _, b := range row.Bands {
		s += fmt.Sprintf("%s %d-%d ", b.Stand, b.From, b.To)
	}
	return s
}

func rowsOf(r *rivalsView) map[string]rivalRow {
	rows := map[string]rivalRow{}
	for _, g := range r.Groups {
		for _, row := range g.Rows {
			rows[g.Stand+" "+row.Text] = row
		}
	}
	return rows
}

func TestRivals(t *testing.T) {
	claim := compared("Osric", "stronger", "Pell")
	claim.Source, claim.Speaker = "speech", "Harl"
	borrowed := compared("Osric", "stronger", "Pell")
	borrowed.Temporary = "Tide Form"
	doubtful := compared("Osric", "stronger", "Pell")
	doubtful.Problems = []string{"evidence not in chapter"}
	past := compared("Osric", "stronger", "Pell")
	past.Time = "past"
	cast := []novel.CheckedEntity{entity("Harl", "character"), entity("Sela", "character"), entity("Brun", "monster")}
	with := func(n int, events ...novel.CheckedEvent) novel.Extraction {
		x := chapter(n, events...)
		x.Entities = append(x.Entities, cast...)
		return x
	}
	chapters := []novel.Extraction{
		with(1, compared("Pell", "stronger", "Osric"), compared("Osric", "stronger", "Brun"), compared("Sela", "equal", "Osric")),
		with(2, claim, borrowed, doubtful, past, compared("Osric", "weaker", "Pell"), compared("Brun", "weaker", "Osric")),
		// Of two statements in one chapter the later one counts.
		with(3, compared("Osric", "equal", "Pell"), compared("Osric", "stronger", "Pell")),
		with(4, event("combat", "Osric", "Pell", "Osric beats Pell.", novel.Value{Attribute: "outcome", Value: "won", Kind: novel.Absolute})),
	}
	v := loaded(t, chapters)
	of := func(v *view, name string) *rivalsView {
		i := slices.IndexFunc(v.entities, func(e names.Entity) bool { return e.Name == name })
		return v.rivals(i, v.entries())
	}
	r := of(v, "Osric")
	if r == nil {
		t.Fatal("got no rivals")
	}
	rows := rowsOf(r)
	pell, ok := rows["behind Pell"]
	if !ok || bands(pell) != "ahead 1-3 behind 3-0 " {
		t.Errorf("got the bands %q in %+v", bands(pell), rows)
	}
	if len(pell.Claims) != 1 || pell.Claims[0].Stand != standsBehind || pell.Claims[0].Speaker != "Harl" {
		t.Errorf("got the claims %+v", pell.Claims)
	}
	if len(pell.Fights) != 1 || !pell.Fights[0].Won {
		t.Errorf("got the fights %+v", pell.Fights)
	}
	if got := bands(rows["behind Brun"]); got != "behind 1-0 " {
		t.Errorf("got the bands %q for Brun", got)
	}
	// Sela is compared once only.
	if r.Count != 2 || r.More != 1 || r.Ahead != 0 || len(r.Passed) != 1 || r.Passed[0].Text != "Pell" {
		t.Errorf("got %+v", r)
	}
	if of(v, "Harl") != nil || of(loaded(t, chapters[:1]), "Osric") != nil {
		t.Error("too few statements make a part of the page")
	}
}
