package novel

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestChoicesAreThoseOfTheSchema(t *testing.T) {
	for _, tt := range []struct {
		of    any
		field string
		want  []string
	}{
		{Entity{}, "Kind", EntityKinds}, {Event{}, "Type", EventTypes}, {Event{}, "Change", Changes},
		{Event{}, "Source", Sources}, {Event{}, "Time", Times}, {Value{}, "Kind", ValueKinds},
	} {
		field, _ := reflect.TypeOf(tt.of).FieldByName(tt.field)
		got := strings.Split(strings.ReplaceAll(field.Tag.Get("jsonschema"), "enum=", ""), ",")
		if !slices.Equal(got, tt.want) {
			t.Errorf("%T.%s: the schema has %q and the choices are %q", tt.of, tt.field, got, tt.want)
		}
	}
}

func TestDoubtful(t *testing.T) {
	for problem, want := range map[string]bool{
		EvidenceProblem: true, SelfProblem: true, RecipeProblem: true, ValueProblem("9"): true, SignProblem("9"): true,
		KindProblem("item", "skill"): true, KindProblem("affiliation", "place"): false,
		QuotedProblem: false, "stat without values": false, "speech without a speaker": false,
	} {
		if got := Doubtful([]string{"object not in entity list", problem}); got != want {
			t.Errorf("%q: got %v, want %v", problem, got, want)
		}
	}
}
