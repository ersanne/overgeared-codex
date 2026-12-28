package codex

import (
	"testing"

	"overgeared-codex/internal/novel"
)

func TestLooksBack(t *testing.T) {
	for _, c := range []struct {
		summary, time string
		back          bool
		ago           string
	}{
		{"Osric died seven years ago.", "now", true, "seven years"},
		{"The keep fell over 1,200 years ago.", "now", true, "over 1,200 years"},
		{"Osric died years ago.", "now", true, "years"},
		{"Half a century earlier Pell left the guild.", "now", true, "half a century"},
		{"Osric is long dead.", "now", true, ""},
		{"Osric died.", "past", true, ""},
		{"Osric died two days ago.", "now", false, ""},
		{"Osric falls to Pell.", "now", false, ""},
	} {
		e := Event{Event: novel.Event{Summary: c.summary, Time: c.time}}
		if e.LooksBack() != c.back || e.Ago() != c.ago {
			t.Errorf("%s: got %t and %q", c.summary, e.LooksBack(), e.Ago())
		}
	}
}
