package companion

import (
	"testing"

	"overgeared-codex/internal/fold"
)

func TestItemWindowHoldsEveryValueOnce(t *testing.T) {
	stat := func(attribute, value string, effect bool) fold.Stat {
		return fold.Stat{Attribute: attribute, Value: fold.Statement{Value: value, Effect: effect}}
	}
	e := &entityView{Sheet: valueSheet{Rest: []fold.Stat{
		stat("weight", "40", false), stat("defense", "12", false), stat("attack power", "7~9", false), stat("required level", "80", false),
		stat("durability", "1,500/2,000", false), stat("enhancement", "+3", false), stat("attack power", "+5%", true), stat("agility", "+20", true)}}}
	w := e.ItemWindow()
	if w.Main == nil || w.Main.Value.Value != "7~9" {
		t.Errorf("main is %+v, want the attack power", w.Main)
	}
	if w.Plus == nil || w.Plus.Value.Value != "+3" {
		t.Errorf("plus is %+v, want +3", w.Plus)
	}
	if w.Wear == nil || w.Wear.Left != "1,500" || w.Wear.Share != 75 {
		t.Errorf("wear is %+v, want 1,500 and 75%%", w.Wear)
	}
	if len(w.Requires) != 1 || w.Needs(w.Requires[0]) != "level" {
		t.Errorf("requires %+v, want the level", w.Requires)
	}
	var lines []string
	for _, line := range w.Lines {
		lines = append(lines, line.Attribute+" "+line.Value.Value)
	}
	if want := []string{"attack power +5%", "agility +20", "weight 40", "defense 12"}; len(lines) != len(want) || lines[0] != want[0] || lines[1] != want[1] || lines[2] != want[2] || lines[3] != want[3] {
		t.Errorf("lines are %q, want %q", lines, want)
	}
}

func TestItemWindowKeepsOddValuesAsLines(t *testing.T) {
	e := &entityView{Sheet: valueSheet{Rest: []fold.Stat{
		{Attribute: "durability", Value: fold.Statement{Value: "infinite"}}, {Attribute: "enhancement", Value: fold.Statement{Value: "+0"}},
		{Attribute: "attack power", Value: fold.Statement{Value: "far above that of a common sword"}}}}}
	if w := e.ItemWindow(); w.Main != nil || w.Wear != nil || w.Plus != nil || len(w.Lines) != 3 {
		t.Errorf("the window is %+v, want three lines", w)
	}
}
