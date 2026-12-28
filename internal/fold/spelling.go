package fold

import (
	"regexp"
	"strings"

	"overgeared-codex/internal/novel"
	"overgeared-codex/internal/textmatch"
)

// attributes are other words for an attribute. The prompt fixes the frequent
// ones, and each chapter words the rest in its own way.
var attributes = map[string]string{
	"critical hit chance":       "critical chance",
	"critical hit probability":  "critical chance",
	"critical hit rate":         "critical chance",
	"critical hit damage":       "critical damage",
	"damage received":           "damage taken",
	"cast time":                 "casting time",
	"magic casting time":        "casting time",
	"magic casting speed":       "casting speed",
	"evasion rate":              "evasion",
	"health regeneration":       "health recovery",
	"health recovery rate":      "health recovery",
	"health recovery speed":     "health recovery",
	"mana recovery":             "mana regeneration",
	"mana recovery speed":       "mana regeneration",
	"resource cost":             "resource consumption",
	"stamina cost":              "stamina consumption",
	"item drop chance":          "item drop rate",
	"trigger chance":            "activation chance",
	"dark attribute resistance": "dark resistance",
}

// ratings are the words of the ladder of ratings, and other words for them.
var ratings = map[string]string{
	"myth": "Myth", "mythic": "Myth", "mythical": "Myth",
	"legendary": "Legendary", "legend": "Legendary",
	"unique": "Unique", "epic": "Epic", "rare": "Rare", "normal": "Normal",
	// Remarks that stand behind a rating.
	"growth": "Growth", "set": "Set", "transcendent": "Transcendent",
}

var (
	ratingWord = regexp.MustCompile(`\pL+`)
	// graded fits "S", "SS-grade", "B-class" and "Grade A", with the letters in
	// a group.
	graded = regexp.MustCompile(`^(?i:grade )?([A-Z]{1,4}[+-]*?)(?i:[ -]?(?:grade|class|rated|rank))?$`)
)

// spelled returns a value with its attribute, and a rating also with its value,
// as all chapters should have written it.
func spelled(v novel.Value) novel.Value {
	if word, ok := attributes[textmatch.Normalize(v.Attribute)]; ok {
		v.Attribute = word
	}
	if textmatch.Normalize(v.Attribute) == "rating" {
		v.Value = Rating(v.Value)
	}
	return v
}

// labelled fits "myth rated", "unique-grade" and "epic rating", with the word of
// the rating in a group.
var labelled = regexp.MustCompile(`^(\pL+)[ -](?i:rated|rating|rank|grade|class)$`)

// Rating writes "legendary" as "Legendary", "myth rated" as "Myth" and
// "S-grade" as "S". Everything else stays as the chapter has it.
func Rating(value string) string {
	value = strings.TrimSpace(value)
	if m := graded.FindStringSubmatch(value); m != nil {
		return m[1]
	}
	if m := labelled.FindStringSubmatch(value); m != nil && ratings[strings.ToLower(m[1])] != "" {
		value = m[1]
	}
	return ratingWord.ReplaceAllStringFunc(value, func(word string) string {
		if known, ok := ratings[strings.ToLower(word)]; ok {
			return known
		}
		return word
	})
}
