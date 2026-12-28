package companion

import (
	"encoding/json"
	"testing"
)

func TestNumbersKeepToTheChapter(t *testing.T) {
	web := serveSaga(t)
	page := read(t, web+"/3/numbers", 4, 200)
	lacks(t, after(t, page, "<main"), "Quillon", "Night Court", "Moon Blade")
	lacks(t, read(t, web+"/3/numbers.json", 4, 200), "Quillon", "Night Court", "Moon Blade")
	for _, path := range []string{"/4/numbers", "/4/numbers.json"} {
		lacks(t, read(t, web+path, 3, 403), "Quillon", "Night Court", "Moon Blade")
	}
	contains(t, get(t, web+"/3", 200), `href="/3/numbers"`)
}

func TestNumbers(t *testing.T) {
	page := get(t, serveSaga(t)+"/3/numbers", 200)
	// Osric, Pell, Harl, the Lanterns and two items. The fight that the second
	// chapter tells from both sides is one.
	inOrder(t, page, "<b>6</b> things and people", "<b>5</b> ties", "<b>13</b> statements", "<b>1</b> fight", "Tied to the most others", ">Osric</a>", ">3</b>")
	inOrder(t, page, "Named together most", ">Osric</a>", ">Pell</a>", "<b>3</b>", "Fullest chapter", "Chapter 2", "<b>7</b>")
}

func TestMeshLinksPairs(t *testing.T) {
	var got struct {
		Nodes [][]any
		Links [][4]int
	}
	if err := json.Unmarshal([]byte(get(t, serveSaga(t)+"/3/numbers.json", 200)), &got); err != nil {
		t.Fatal(err)
	}
	found := map[[2]string][2]int{}
	for _, l := range got.Links {
		found[[2]string{got.Nodes[l[0]][1].(string), got.Nodes[l[1]][1].(string)}] = [2]int{l[2], l[3]}
	}
	for pair, want := range map[[2]string][2]int{
		{"Osric", "Pell"}:      {3, 2}, // two sides of a fight and a rivalry
		{"Osric", "Lanterns"}:  {1, 1},
		{"Pell", "Salt Cloak"}: {1, 1},
	} {
		if found[pair] != want {
			t.Errorf("%v: got %v, want %v, in %v", pair, found[pair], want, found)
		}
	}
	for _, n := range got.Nodes {
		if n[1] == "Tin Lantern" {
			t.Error("an item without ties is drawn")
		}
	}
}

func TestMeanText(t *testing.T) {
	for mean, want := range map[float64]string{0.25: "0.3", 1.4: "1.4", 3: "3", 38.6: "39"} {
		if got := meanText(mean); got != want {
			t.Errorf("meanText(%v) = %q, want %q", mean, got, want)
		}
	}
}
