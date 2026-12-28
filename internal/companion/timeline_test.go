package companion

import (
	"slices"
	"testing"
)

func points(pairs ...int) []pointView {
	var all []pointView
	for i := 0; i < len(pairs); i += 2 {
		all = append(all, pointView{Chapter: pairs[i], Level: pairs[i+1]})
	}
	return all
}

func TestStepPath(t *testing.T) {
	line := &timelineView{From: 1, To: 101, View: 51, Max: 100,
		Series: []seriesView{{Name: "Osric", Points: points(11, 25, 51, 100)}}}
	c := line.chart(200, 120, padding{top: 20})
	if got, want := c.Lines[0].Path, "M20 95H100V20H200"; got != want {
		t.Errorf("path %s, want %s", got, want)
	}
	if got, want := c.Lines[0].Area, "M20 95H100V20H200V120H20Z"; got != want {
		t.Errorf("area %s, want %s", got, want)
	}
	if c.X(1) != 0 || c.X(101) != 200 || c.Y(0) != 120 || c.Y(100) != 20 {
		t.Errorf("scale: %v %v %v %v", c.X(1), c.X(101), c.Y(0), c.Y(100))
	}
	if c.Cursor != 100 {
		t.Errorf("cursor %v", c.Cursor)
	}
}

// The bookmark is the right edge, also when it is the first chapter.
func TestFirstChapter(t *testing.T) {
	line := &timelineView{From: 1, To: 1, View: 1, Max: 4, Series: []seriesView{{Points: points(1, 4)}}}
	c := line.chart(800, 320, padding{right: 120, top: 30, bottom: 30})
	if c.X(1) != c.Right {
		t.Errorf("chapter 1 at %v of %v", c.X(1), c.Right)
	}
}

func TestChapterNumbers(t *testing.T) {
	for _, to := range []int{3, 60, 412, 2000} {
		c := (&timelineView{From: 1, To: to, View: to, Max: 1}).chart(800, 320, padding{right: 120, top: 30, bottom: 30})
		for i, l := range c.Labels {
			if l.Chapter > to || i > 0 && l.X-c.Labels[i-1].X < labelSpace {
				t.Errorf("to %d: numbers %+v", to, c.Labels)
				break
			}
		}
	}
	c := (&timelineView{From: 1, To: 412, View: 412, Max: 1}).chart(800, 320, padding{right: 120, top: 30, bottom: 30})
	if len(c.Labels) == 0 || c.Labels[0].Chapter != 50 {
		t.Errorf("got %+v", c.Labels)
	}
}

func TestLevelLines(t *testing.T) {
	for highest, step := range map[int]int{4: 1, 20: 5, 99: 25, 203: 50, 800: 250, 4000: 1000} {
		if got := levelStep(highest); got != step {
			t.Errorf("highest %d: step %d, want %d", highest, got, step)
		}
	}
}

func TestStepLabels(t *testing.T) {
	line := &timelineView{From: 1, To: 400, View: 200, Max: 200}
	var lead []pointView
	for n := 1; n <= 400; n += 10 {
		lead = append(lead, pointView{Chapter: n, Level: (n + 1) / 2})
	}
	line.Series = []seriesView{{Points: lead}}
	c := line.chart(800, 320, padding{right: 120, top: 30, bottom: 30})
	c.Steps = c.steps(line)
	if len(c.Steps) < 3 || len(c.Steps) > maxSteps {
		t.Fatalf("got %+v", c.Steps)
	}
	width := c.Right - c.Left
	for i, s := range c.Steps {
		if s.X > c.Right-0.12*width || i > 0 && s.X-c.Steps[i-1].X < 0.15*width {
			t.Errorf("badly placed: %+v", c.Steps)
		}
		if s.Linked != (s.Chapter <= line.View) {
			t.Errorf("chapter %d linked: %t", s.Chapter, s.Linked)
		}
	}
}

func TestGapsAreMerged(t *testing.T) {
	c := (&timelineView{From: 1, To: 101, View: 101, Max: 1, Missing: []int{3, 4, 5, 9}}).chart(100, 10, padding{})
	if len(c.Gaps) != 2 || c.Gaps[0].Width != 3 || c.Gaps[1].Width != 2 {
		t.Errorf("got %+v", c.Gaps)
	}
}

func TestLinked(t *testing.T) {
	got := linked("Pell hands Osric the lamp.", refView{Text: "Osric", ID: 1}, refView{Text: "Pell", ID: 2}, refView{Text: "lamp"})
	want := []segment{{"Pell", 2}, {" hands ", 0}, {"Osric", 1}, {" the lamp.", 0}}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v", got)
	}
}

// The names carry the levels at the chapter shown, and a series that has not
// started by then has none.
func TestLevelsOfTheChapterShown(t *testing.T) {
	line := &timelineView{From: 1, To: 100, View: 40, Max: 90, Series: []seriesView{
		{Name: "Osric", Points: points(1, 10, 30, 20, 80, 90)},
		{Name: "Pell", Points: points(50, 30, 60, 40)},
	}}
	c := line.chart(800, 320, padding{right: 120, top: 30, bottom: 30})
	if got := c.Lines[0]; !got.Stated || got.Level != 20 || got.DotY != c.Y(20) {
		t.Errorf("got %+v", got)
	}
	if c.Lines[1].Stated {
		t.Errorf("a level before the first stated one: %+v", c.Lines[1])
	}
}

// A phone has room for few of the numbers below the ground, and the last one is
// the bookmark.
func TestNumbersBelowTheGround(t *testing.T) {
	for to, want := range map[int][2][]int{
		1:   {{1}, {1}},
		90:  {{10, 20, 30, 40, 50, 60, 70, 80, 90}, {50, 90}},
		446: {{50, 100, 150, 200, 250, 300, 350, 400, 446}, {250, 446}},
	} {
		v := &view{Upto: to, Timeline: &timelineView{From: 1, To: to, View: to, Max: 1}}
		var all, few []int
		for _, n := range v.Land().Numbers {
			all = append(all, n.Chapter)
			if n.Few {
				few = append(few, n.Chapter)
			}
		}
		if !slices.Equal(all, want[0]) || !slices.Equal(few, want[1]) {
			t.Errorf("to %d: got %v and %v on a phone, want %v", to, all, few, want)
		}
	}
}

// The mark of a chapter page is where the chapter is, and there is none for the
// chapter shown.
func TestPageMark(t *testing.T) {
	v := &view{Upto: 401, Timeline: &timelineView{From: 1, To: 401, View: 401, Max: 1}, Chapter: &chapterView{Number: 401}}
	if got := v.Land().Page; got != -1 {
		t.Errorf("the chapter shown: got %v", got)
	}
	v.Chapter.Number = 101
	if got := v.Land().Page; got != 25 {
		t.Errorf("got %v", got)
	}
}

// The fire is as high as the chapter shown is near the bookmark, and never out.
func TestTheFireFollowsTheChapter(t *testing.T) {
	at := func(chapter int) *landView {
		return (&view{Upto: chapter, known: &known{}, Home: &homeView{}, Timeline: &timelineView{From: 1, To: 101, View: chapter, Max: 1}}).Land()
	}
	early, late := at(1), at(101)
	if early.Fire() != 0.3 || late.Fire() != 1 {
		t.Errorf("got fire %v and %v", early.Fire(), late.Fire())
	}
	if early.At != 0 || late.At != 100 {
		t.Errorf("got the chapter at %v and %v", early.At, late.At)
	}
}

// Behind the first one stand the others, the highest farthest away, and one
// that is hidden has no name.
func TestRidgesBehind(t *testing.T) {
	v := &view{Upto: 100, known: &known{}, Home: &homeView{}, Timeline: &timelineView{From: 1, To: 100, View: 100, Max: 100, Series: []seriesView{
		{Name: "Osric", Points: points(1, 50)},
		{Name: "Pell", Points: points(1, 20)},
		{Name: "Runa", Points: points(1, 100)},
	}}}
	l := v.Land()
	if l.Scene != homeScene || l.Word != "Osric" || l.Number != "50" || !l.Live || l.Low {
		t.Errorf("got %q %q %q", l.Scene, l.Word, l.Number)
	}
	if len(l.Backs) != 2 || l.Backs[0].Name != "Runa" || l.Backs[1].Name != "Pell" {
		t.Fatalf("got %+v", l.Backs)
	}
	if !l.Backs[0].Named || l.Backs[0].NameLevel != 100 || l.Backs[1].Named {
		t.Errorf("names: %+v", l.Backs)
	}
	// The hidden name stands where the chapter shown is, for when it is pointed at.
	if b := l.Backs[1]; b.NameX != 100 || b.NameY != 80 || b.NameLevel != 20 {
		t.Errorf("the hidden name: %+v", b)
	}
}

func TestALostLevelIsDrawnThin(t *testing.T) {
	c := &chartView{Left: 0, Right: 100, Top: 0, Bottom: 100, from: 1, to: 101, max: 100}
	at := func(chapter, level int) pointView { return pointView{Chapter: chapter, Level: level} }
	line, lost := c.parted([]pointView{at(1, 50), at(11, 10), at(21, 50), at(31, 80)})
	if want := "M0 50H10M10 90H20M20 50H30V20H100"; line != want {
		t.Errorf("line: got %s, want %s", line, want)
	}
	if want := "M10 50V90M20 90V50"; lost != want {
		t.Errorf("lost: got %s, want %s", lost, want)
	}
}

// The land follows whoever the page is about, also if the reader does not.
func TestTheLandFollowsThePage(t *testing.T) {
	web := serveSaga(t)
	page := get(t, web+find(t, web, "3", "Osric"), 200)
	contains(t, page, "data-own", `aria-current="page"><svg class="i" width="24" height="24" aria-hidden="true"><use href="#helm"/></svg><span>Characters</span>`)
	inOrder(t, page, `data-series="Osric"`, ">Osric</span></h1>")
	lacks(t, get(t, web+"/3/characters", 200), "data-own")
	contains(t, get(t, web+find(t, web, "3", "Lanterns"), 200), `aria-current="page"><svg class="i" width="24" height="24" aria-hidden="true"><use href="#shield"/></svg><span>Factions</span>`)
}
