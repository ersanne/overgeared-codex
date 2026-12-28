package names

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// Candidate is a pair of names that may belong to one entity.
type Candidate struct {
	Pair
	// Why says what suggests it.
	Why []string
	// Together lists chapters that list both names as separate entities.
	Together []int
}

// Candidates returns the pairs that code cannot settle and nobody has
// decided.
func (b *Book) Candidates() []Candidate {
	found := map[Pair][]string{}
	add := func(x, y Name, format string, args ...any) {
		pair := NewPair(x, y)
		if _, decided := b.decisions[pair]; decided || x == y {
			return
		}
		if why := fmt.Sprintf(format, args...); !slices.Contains(found[pair], why) && len(found[pair]) < 4 {
			found[pair] = append(found[pair], why)
		}
	}
	b.stated(add)
	b.alike(add)
	b.renamed(add)

	var out []Candidate
	for pair, why := range found {
		out = append(out, Candidate{Pair: pair, Why: why, Together: b.together(pair)})
	}
	slices.SortFunc(out, func(x, y Candidate) int { return cmp.Or(compareNames(x.A, y.A), compareNames(x.B, y.B)) })
	return out
}

type addFunc func(x, y Name, format string, args ...any)

// stated finds aliases that a chapter gives and that name an entity
// themselves, and aliases that several names share.
func (b *Book) stated(add addFunc) {
	claims := map[Name][]Name{}
	for _, id := range b.order {
		for _, m := range b.names[id].mentions {
			for _, alias := range m.Aliases {
				other := Of(alias, m.Kind)
				if other.Key == "" || other == id {
					continue
				}
				if b.names[other] != nil {
					add(id, other, "chapter %d calls %q also %q", m.Chapter, m.Name, alias)
				} else if b.label(alias, m) {
					claims[other] = append(claims[other], id)
				}
			}
		}
	}
	for alias, ids := range claims {
		for i, x := range ids {
			for _, y := range ids[i+1:] {
				add(x, y, "chapters call both %q", alias.Key)
			}
		}
	}
}

// alike finds names of one kind that are spelled alike or contain each
// other, and names that are spelled the same and differ in kind.
func (b *Book) alike(add addFunc) {
	byKey := map[string][]Name{}
	for _, id := range b.order {
		for _, other := range byKey[id.Key] {
			add(id, other, "the same name for things of a different kind")
		}
		byKey[id.Key] = append(byKey[id.Key], id)
	}
	for i, x := range b.order {
		for _, y := range b.order[i+1:] {
			if x.Family != y.Family || x.isNarrator() || y.isNarrator() {
				continue
			}
			short, long := x.Key, y.Key
			if len(short) > len(long) {
				short, long = long, short
			}
			close := close(short, long)
			reordered := sameWords(x, y)
			// Ranks build on each other: a master smith is not a smith by
			// another name.
			part := x.Family != "rank" && contains(long, short)
			if !close && !part && !reordered || !b.shareKind(x, y) {
				continue
			}
			switch {
			case close:
				add(x, y, "spelled alike")
			case part:
				add(x, y, "one name contains the other")
			default:
				add(x, y, "the same but for the order of the words or a word for the members")
			}
		}
	}
}

// renamed finds characters that appear after another one is gone and have
// the same rare things.
func (b *Book) renamed(add addFunc) {
	owners := map[Name][]Name{}
	for _, id := range b.order {
		if !b.is(id, "character") || id.isNarrator() {
			continue
		}
		for _, m := range b.names[id].mentions {
			for _, thing := range m.Has {
				if !slices.Contains(owners[thing], id) {
					owners[thing] = append(owners[thing], id)
				}
			}
		}
	}
	shared := map[Pair]int{}
	for _, ids := range owners {
		if len(ids) > 3 {
			continue
		}
		for i, x := range ids {
			for _, y := range ids[i+1:] {
				if b.names[x].last < b.names[y].first || b.names[y].last < b.names[x].first {
					shared[NewPair(x, y)]++
				}
			}
		}
	}
	for pair, n := range shared {
		if n >= 2 {
			add(pair.A, pair.B, "one appears after the other is gone, with %d of the same skills, items or titles", n)
		}
	}
}

func (b *Book) together(p Pair) []int {
	var chapters []int
	for _, m := range b.names[p.A].mentions {
		if slices.ContainsFunc(b.names[p.B].mentions, func(o Mention) bool { return o.Chapter == m.Chapter }) && !slices.Contains(chapters, m.Chapter) {
			chapters = append(chapters, m.Chapter)
		}
	}
	return chapters
}

// contains reports whether a name holds the words of a shorter one. Words
// that are the start of each other, such as "north" and "northern", count as
// the same in names of several words.
func contains(long, short string) bool {
	if strings.Contains(" "+long+" ", " "+short+" ") {
		return true
	}
	words, parts := strings.Fields(long), strings.Fields(short)
	if len(parts) < 2 {
		return false
	}
	at := 0
	for _, part := range parts {
		for at < len(words) && !sameWord(words[at], part) {
			at++
		}
		if at == len(words) {
			return false
		}
		at++
	}
	return true
}

// memberWords stand for the whole of a faction when they follow or precede its
// name, as in "followers of Oru" for the church of Oru.
var memberWords = []string{"church", "follower", "believer", "worshipper", "priest", "guild", "clan", "company", "group"}

// sameWords reports whether two names consist of the same words, whatever their
// order, number and case, and for factions whatever word says that they are one.
func sameWords(x, y Name) bool {
	words := func(id Name) []string {
		var all, own []string
		for _, w := range strings.Fields(id.Key) {
			w = strings.TrimSuffix(strings.TrimSuffix(w, "'s"), "'")
			if w == "of" || w == "the" || w == "" {
				continue
			}
			if len(w) >= 4 && !strings.HasSuffix(w, "ss") {
				w = strings.TrimSuffix(w, "s")
			}
			all = append(all, w)
			if id.Family != families["faction"] || !slices.Contains(memberWords, w) {
				own = append(own, w)
			}
		}
		if len(own) == 0 {
			own = all
		}
		slices.Sort(own)
		return own
	}
	return slices.Equal(words(x), words(y))
}

func sameWord(x, y string) bool {
	if x == y {
		return true
	}
	return min(len(x), len(y)) >= 4 && !strings.Contains(x+y, "'") && (strings.HasPrefix(x, y) || strings.HasPrefix(y, x))
}

// close reports whether two names are one typo apart, or two if they are
// long.
func close(short, long string) bool {
	x, y := []rune(short), []rune(long)
	limit := 0
	switch {
	case len(x) >= 7:
		limit = 2
	case len(x) >= 4:
		limit = 1
	}
	return limit > 0 && len(y)-len(x) <= limit && distance(x, y) <= limit
}

// distance counts the letters to insert, delete, replace or swap with their
// neighbour to turn x into y.
func distance(x, y []rune) int {
	before, last := make([]int, len(y)+1), make([]int, len(y)+1)
	for j := range last {
		last[j] = j
	}
	for i := 1; i <= len(x); i++ {
		row := make([]int, len(y)+1)
		row[0] = i
		for j := 1; j <= len(y); j++ {
			cost := 1
			if x[i-1] == y[j-1] {
				cost = 0
			}
			row[j] = min(last[j]+1, row[j-1]+1, last[j-1]+cost)
			if i > 1 && j > 1 && x[i-1] == y[j-2] && x[i-2] == y[j-1] {
				row[j] = min(row[j], before[j-2]+1)
			}
		}
		before, last = last, row
	}
	return last[len(y)]
}
