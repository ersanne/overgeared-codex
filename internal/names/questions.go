package names

import (
	"cmp"
	_ "embed"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// JudgePrompt tells a model how to answer a Question.
//
//go:embed judge.md
var JudgePrompt string

const (
	// Pairs that the model judges in one request. Pairs that share a name
	// go together, so that their verdicts fit each other.
	pairsPerQuestion = 8
	// Notes on a name: how many descriptions and quotes the model sees, and
	// how long a quote may be.
	maxDescriptions = 4
	maxQuotes       = 3
	maxQuote        = 240
)

// Question is a set of pairs to judge in one request.
type Question struct {
	Pairs []Candidate
	// Text is what the model reads.
	Text string
	// seen is the last chapter that the notes on each pair draw on.
	seen []int
}

// Answers is what a model says about a Question.
type Answers struct {
	Answers []Answer `json:"answers"`
}

// Answer is what a model says about one pair.
type Answer struct {
	Pair    int    `json:"pair"`
	Reason  string `json:"reason"`
	Verdict string `json:"verdict" jsonschema:"enum=same,enum=different,enum=unsure"`
	How     string `json:"how" jsonschema:"enum=spelling,enum=identity,enum=none"`
	Chapter int    `json:"chapter"`
}

// Questions groups the candidates into requests.
func (b *Book) Questions(candidates []Candidate) []Question {
	var questions []Question
	left := slices.Clone(candidates)
	for len(left) > 0 {
		group := []Candidate{left[0]}
		left = left[1:]
		// Follow the names from pair to pair until the request is full.
		for len(group) < pairsPerQuestion {
			i := slices.IndexFunc(left, func(c Candidate) bool {
				return slices.ContainsFunc(group, func(g Candidate) bool {
					return c.A == g.A || c.A == g.B || c.B == g.A || c.B == g.B
				})
			})
			if i < 0 {
				break
			}
			group = append(group, left[i])
			left = slices.Delete(left, i, i+1)
		}
		// Small groups share a request, which saves repeating the
		// instructions.
		if n := len(questions); n > 0 && len(questions[n-1].Pairs)+len(group) <= pairsPerQuestion {
			questions[n-1].Pairs = append(questions[n-1].Pairs, group...)
		} else {
			questions = append(questions, Question{Pairs: group})
		}
	}
	for i := range questions {
		b.write(&questions[i])
	}
	return questions
}

func (b *Book) write(q *Question) {
	var text strings.Builder
	numbers := map[Name]int{}
	seen := map[Name]int{}
	text.WriteString("<names>\n")
	for _, c := range q.Pairs {
		for _, id := range []Name{c.A, c.B} {
			if numbers[id] == 0 {
				numbers[id] = len(numbers) + 1
				seen[id] = b.notes(&text, numbers[id], id)
			}
		}
	}
	text.WriteString("</names>\n\n<pairs>\n")
	for i, c := range q.Pairs {
		fmt.Fprintf(&text, "Pair %d: name %d %q and name %d %q. Why it is asked: %s.", i+1,
			numbers[c.A], b.Spelling(c.A), numbers[c.B], b.Spelling(c.B), strings.Join(c.Why, "; "))
		if len(c.Together) > 0 {
			shown := c.Together[:min(len(c.Together), 5)]
			fmt.Fprintf(&text, " Listed as two things in %d chapters, such as %s.", len(c.Together), strings.Trim(strings.Join(strings.Fields(fmt.Sprint(shown)), ", "), "[]"))
		}
		text.WriteString("\n")
		q.seen = append(q.seen, max(seen[c.A], seen[c.B]))
	}
	text.WriteString("</pairs>\n\nJudge every pair.")
	q.Text = text.String()
}

// notes writes what the chapters say about a name and returns the last
// chapter it quotes.
func (b *Book) notes(text *strings.Builder, number int, id Name) int {
	r := b.names[id]
	kinds := map[string]int{}
	var order []string
	chapters := map[int]bool{}
	for _, m := range r.mentions {
		if kinds[m.Kind]++; kinds[m.Kind] == 1 {
			order = append(order, m.Kind)
		}
		chapters[m.Chapter] = true
	}
	slices.SortStableFunc(order, func(x, y string) int { return cmp.Compare(kinds[y], kinds[x]) })
	fmt.Fprintf(text, "%d. %q (%s), in %d chapters from %d to %d\n", number, b.Spelling(id), strings.Join(order, ", "), len(chapters), r.first, r.last)

	last := r.last
	described := spread(r.mentions, maxDescriptions, func(m Mention) bool { return m.Description != "" })
	for _, m := range described {
		fmt.Fprintf(text, "   - chapter %d: %s\n", m.Chapter, m.Description)
	}
	for _, m := range spread(r.mentions, maxQuotes, func(m Mention) bool { return len(m.Quotes) > 0 }) {
		quote := []rune(strings.Join(strings.Fields(m.Quotes[0]), " "))
		if len(quote) > maxQuote {
			quote = append(quote[:maxQuote], '…')
		}
		fmt.Fprintf(text, "   - chapter %d, quote: %s\n", m.Chapter, string(quote))
	}
	return last
}

// spread returns up to n of the mentions that fit, from the first to the
// last.
func spread(mentions []Mention, n int, fits func(Mention) bool) []Mention {
	var all []Mention
	for _, m := range mentions {
		if fits(m) {
			all = append(all, m)
		}
	}
	if len(all) <= n {
		return all
	}
	var some []Mention
	for i := range n {
		some = append(some, all[i*(len(all)-1)/(n-1)])
	}
	return some
}

// Size returns the number of characters of a request.
func (q Question) Size() int { return len(JudgePrompt) + len(q.Text) }

// Answered returns the decisions that the answers of a model make about the
// pairs of q.
func (b *Book) Answered(q Question, out Answers, model string) ([]Decision, error) {
	byPair := map[int]Answer{}
	for _, a := range out.Answers {
		if a.Pair < 1 || a.Pair > len(q.Pairs) || byPair[a.Pair].Pair != 0 {
			return nil, errors.New("the answer names a pair that was not asked, or one twice")
		}
		byPair[a.Pair] = a
	}
	var decisions []Decision
	for i, c := range q.Pairs {
		a, ok := byPair[i+1]
		if !ok {
			return nil, errors.New("the answer leaves out a pair")
		}
		d := Decision{Pair: c.Pair, Verdict: Verdict(a.Verdict), Reason: a.Reason, Seen: q.seen[i], By: ByModel, Model: model}
		if d.Verdict == Same && a.How != "spelling" {
			d.From = b.reveal(c.Pair, a.Chapter)
		}
		decisions = append(decisions, d)
	}
	return decisions, nil
}

// reveal returns the chapter from which on a reader knows that two names
// are one: the chapter the model gives, but not one in which the reader
// does not know both names. Without a chapter it is the last one that the
// notes can draw on.
func (b *Book) reveal(p Pair, chapter int) int {
	x, y := b.names[p.A], b.names[p.B]
	if chapter <= 0 {
		return max(x.last, y.last)
	}
	return max(chapter, x.first, y.first)
}
