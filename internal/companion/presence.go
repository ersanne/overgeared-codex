package companion

import (
	"fmt"
	"strings"

	"overgeared-codex/internal/codex"
)

// presenceBins is the most stretches that the chapters are cut into to show
// where something appears.
const presenceBins = 100

// presenceView shows in which chapters something appears, from the first to
// the one of the page. Every stretch of chapters is a cell, which is the
// stronger the more of its chapters name the thing.
type presenceView struct {
	// Width is that of the drawing, which has a unit for every cell.
	Width int
	// Shades are the cells by strength, the weakest first.
	Shades []shade
	// Size is how many chapters a cell stands for.
	Size int
	// Said is the drawing in words.
	Said string
}

type shade struct {
	Class string
	Path  string
}

// binSize is how many chapters a cell stands for if upto chapters have to fit.
func binSize(upto int) int { return max(1, (upto+presenceBins-1)/presenceBins) }

// Scale numbers the chapters below a drawing of presence.
func (v *view) Scale() []axisLabel { return scale(v.Upto) }

// stretches returns how many chapters of every stretch name an entity, and how many
// chapters a stretch has.
func (v *view) stretches(i int) (counts []int, size int) {
	size = binSize(v.Upto)
	counts = make([]int, (v.Upto+size-1)/size)
	last := 0
	for _, id := range v.entities[i].Mentions {
		// The mentions are in the order of the chapters.
		if n := codex.Chapter(id); n != last {
			counts[(n-1)/size]++
			last = n
		}
	}
	return counts, size
}

// presence returns where an entity appears.
func (v *view) presence(i int) presenceView {
	e := v.entities[i]
	named, size := v.stretches(i)
	const steps = 4
	var paths [steps]strings.Builder
	for bin, n := range named {
		if n == 0 {
			continue
		}
		step := (n*steps - 1) / size
		// The last cell can stand for fewer chapters, and is no weaker for it.
		if rest := v.Upto - bin*size; rest < size {
			step = (n*steps - 1) / rest
		}
		fmt.Fprintf(&paths[step], "M%d 0h1v1h-1z", bin)
	}
	p := presenceView{Width: len(named), Size: size,
		Said: fmt.Sprintf("In %d of %d chapters, first in %d, last in %d", e.Chapters, v.Upto, e.First, e.Last)}
	for step := range paths {
		if path := paths[step].String(); path != "" {
			p.Shades = append(p.Shades, shade{fmt.Sprintf("p%d", step+1), path})
		}
	}
	return p
}
