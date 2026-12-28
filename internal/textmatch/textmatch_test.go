package textmatch

import (
	"reflect"
	"testing"
)

const sample = "Maren lifted the hammer and struck the ingot, again and again.\n\n" +
	"Level: 14 (20/300)\n\n* Forged items last longer.\n\nStrength: 12 Stamina: 9\n\n" +
	"\u201cToo slow,\u201d Old Tobben said. \u314b\u314b\u314b he laughed until dusk. Weight: 1,050 of 1."

func TestNormalize(t *testing.T) {
	got := Normalize("  \u201cToo\n\n slow\u2026\u201d  Old\u00a0TOBBEN \u2014 said ")
	if want := `"too slow..." old tobben - said`; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestLocate(t *testing.T) {
	text := NewText(sample)
	tests := []struct {
		name  string
		quote string
		parts int // 0: the text does not hold the quote
	}{
		{"one passage", "struck the ingot, again", 1},
		{"a short passage on its own", "Stamina: 9", 1},
		{"straight quotes and other spacing", `"Too  slow," Old Tobben said.`, 1},
		{"cut short and closed with a full stop", "Maren lifted the hammer and struck the ingot.", 1},
		{"lines joined with one left out", "Level: 14 (20/300) Strength: 12 Stamina: 9", 2},
		{"sentences joined with an ellipsis", "Maren lifted the hammer... he laughed until dusk.", 2},
		{"a changed letter that takes several bytes", "Old Tobben said. \u314b\u314b\u314e he laughed until dusk", 0},
		{"a changed word", "Maren raised the hammer and struck the ingot", 0},
		{"a sentence that is not there", "Maren reached level 15 that night.", 0},
		{"a made-up line after a real one", "Level: 14 (20/300) Agility: 30", 0},
		{"nothing", "  ", 0},
	}
	for _, tt := range tests {
		if got := len(text.Locate(tt.quote)); got != tt.parts {
			t.Errorf("%s: Locate(%q) found %d passages, want %d", tt.name, tt.quote, got, tt.parts)
		}
	}
}

func TestSpansMapToTheOriginal(t *testing.T) {
	text := NewText(sample)
	for _, quote := range []string{`"Too slow," Old Tobben said.`, "\u314b\u314b\u314b he laughed", "Strength: 12"} {
		spans := text.Locate(quote)
		if len(spans) != 1 {
			t.Fatalf("Locate(%q) = %v", quote, spans)
		}
		start, end := text.OriginalSpan(spans[0])
		if got := Normalize(sample[start:end]); got != Normalize(quote) {
			t.Errorf("OriginalSpan of %q covers %q", quote, sample[start:end])
		}
		if got := text.NormSpan(start, end); !reflect.DeepEqual(got, spans[0]) {
			t.Errorf("NormSpan(%d, %d) = %v, want %v", start, end, got, spans[0])
		}
	}
}

func TestFindToken(t *testing.T) {
	text := NewText(sample)
	all := Span{0, len(text.Norm)}
	find := func(token string, from int) string {
		span, ok := text.FindToken(token, all, from)
		if !ok {
			return ""
		}
		// A little context shows which occurrence was found.
		return text.Norm[max(span.Start-10, 0):span.End]
	}
	tests := []struct {
		token, after, want string
	}{
		{"14", "", "n. level: 14"},
		{"1", "", " 1,050 of 1"}, // not the 1 of 14, 12 or 1,050
		{"9", "", " stamina: 9"},
		{"12", "", "strength: 12"},
		{"20/300", "", "evel: 14 (20/300"},
		{"300", "", "l: 14 (20/300"}, // a number after a slash stands on its own
		{"again", "again", "again and again"},
		{"tobben", "", `low," old tobben`},
		{"ob", "", ""}, // not inside a word
	}
	for _, tt := range tests {
		from := 0
		if tt.after != "" {
			span, _ := text.FindToken(tt.after, all, 0)
			from = span.End
		}
		if got := find(tt.token, from); got != tt.want {
			t.Errorf("FindToken(%q) found %q, want %q", tt.token, got, tt.want)
		}
	}
}

func TestBrokenMarks(t *testing.T) {
	text := NewText("The smith'\u0099s forge'\u201dan old one'\u201dwas cold. '\u009cLeave it,'\u009d said Maren.")
	for _, quote := range []string{"The smith's forge", "forge\u2014an old one\u2014was cold.", "\u201cLeave it,\u201d said Maren.", "The smith'\u0099s forge"} {
		if len(text.Locate(quote)) != 1 {
			t.Errorf("%q is not found in %q", quote, text.Norm)
		}
	}
	span := text.Locate("forge\u2014an old")[0]
	if start, end := text.OriginalSpan(span); text.Original[start:end] != "forge'\u201dan old" {
		t.Errorf("got the passage %q", text.Original[start:end])
	}
}
