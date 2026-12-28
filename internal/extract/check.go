package extract

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"overgeared-codex/internal/novel"
	"overgeared-codex/internal/textmatch"
)

// The kind of entity that the object of a link must be.
var objectKinds = map[string][]string{
	"class":       {"class"},
	"title":       {"title"},
	"skill":       {"skill"},
	"item":        {"item"},
	"quest":       {"quest"},
	"affiliation": {"faction", "character", "place", "monster"},
}

// What can happen to a tie. A quest is taken on and brought to an end, and
// everything else is had and lost.
var (
	tieChanges   = []string{"has", "gains", "loses"}
	questChanges = []string{"has", "gains", "loses", "completes", "fails"}
)

// What the subject of a comparison is to its object.
var standings = []string{"stronger", "weaker", "equal"}

var outcomes = []string{"won", "lost", "draw", "unresolved"}

// Words by which a sentence states that a number is taken away.
var reduction = regexp.MustCompile(`\b(reduc\w*|decreas\w*|drop\w*|lower(s|ed|ing)?|los[te]s?|losing|fell|falls?|fallen|deduct\w*)\b`)

// Attributes that are a reduction by their name, so that their value is
// written without a sign.
var reducing = regexp.MustCompile(`penalty|damage|cost|loss|reduc|decreas`)

// Words that turn the passage after a word of reduction into a threshold or
// a gain, as in "once durability drops below 100, all stats increase by 5%".
var turned = regexp.MustCompile(`\b(below|under|increas\w*|ris\w*|gain\w*|recover\w*)\b`)

// A message that reports a level-up without a number.
var levelUp = regexp.MustCompile(`level has (risen|increased|gone up)( again)?[.!\]]`)

// Words by which a quote speaks of how an item is made, and words by which
// it says that the item was made.
var (
	recipe = regexp.MustCompile(`production method|how to make|method to make|recipe|blueprint`)
	made   = regexp.MustCompile(`\b(made|produced|crafted|completed)\b`)
)

// Recheck returns x with the problems that the current checks find.
func Recheck(x novel.Extraction, chapter string) novel.Extraction {
	var out novel.Output
	for _, e := range x.Entities {
		out.Entities = append(out.Entities, e.Entity)
	}
	for _, e := range x.Events {
		out.Events = append(out.Events, e.Event)
	}
	x.Entities, x.Events = check(out, chapter)
	return x
}

// check compares the model's output with the chapter text and with the
// conventions of the prompt. It flags what the text does not support and
// what breaks a convention, and drops nothing, so a reader of the result
// sees what the model got wrong. A flag from wording, such as a reduction
// without a minus sign, is a reason to look and can be mistaken.
func check(out novel.Output, chapter string) ([]novel.CheckedEntity, []novel.CheckedEvent) {
	text := textmatch.NewText(chapter)

	entities := make([]novel.CheckedEntity, len(out.Entities))
	kinds := kindsOf{}
	owners := map[string]int{} // normalized name to the entity that has it
	for i, e := range out.Entities {
		entities[i].Entity = e
		if slices.Contains(kinds.of(e.Name), e.Kind) {
			entities[i].Problems = append(entities[i].Problems, "name listed twice")
		}
		kinds.add(e.Name, e.Kind)
		owners[textmatch.Normalize(e.Name)] = i
		// A description the model wrote for an unnamed entity is not a quote.
		if e.Named && !text.Contains(e.Name) {
			entities[i].Problems = append(entities[i].Problems, novel.NameProblem)
		}
	}
	for i, e := range out.Entities {
		for _, alias := range e.Aliases {
			if !text.Contains(alias) {
				entities[i].Problems = append(entities[i].Problems, novel.AliasProblem(alias))
			}
			// Somebody can go by the name of a title that they have.
			if other, ok := owners[textmatch.Normalize(alias)]; ok && other != i && out.Entities[other].Kind == e.Kind {
				entities[i].Problems = append(entities[i].Problems, fmt.Sprintf("alias %q is another entity", alias))
			}
		}
	}

	events := make([]novel.CheckedEvent, len(out.Events))
	for i, e := range out.Events {
		events[i].Event = e
		events[i].Problems = eventProblems(e, kinds, text)
	}
	return entities, events
}

// kindsOf holds the kinds of the entities that have a name, whatever quotes it
// is written with. A quest and a skill can share one.
type kindsOf map[string][]string

func (k kindsOf) add(name, kind string) {
	key := textmatch.Normalize(name)
	k[key] = append(k[key], kind)
}

func (k kindsOf) of(name string) []string { return k[textmatch.Normalize(name)] }

func (k kindsOf) has(name string) bool { return len(k.of(name)) > 0 }

func eventProblems(e novel.Event, kinds kindsOf, text textmatch.Text) []string {
	var problems []string
	flag := func(problem string) {
		if !slices.Contains(problems, problem) {
			problems = append(problems, problem)
		}
	}

	subjects, objects := kinds.of(e.Subject), kinds.of(e.Object)
	if len(subjects) == 0 {
		flag("subject not in entity list")
	}
	if e.Object != "" && len(objects) == 0 {
		flag("object not in entity list")
	}
	if e.Owner != "" && !kinds.has(e.Owner) {
		flag("owner not in entity list")
	}
	if e.Object != "" && e.Object == e.Subject {
		flag(novel.SelfProblem)
	}
	if want := objectKinds[e.Type]; len(objects) > 0 && want != nil && !slices.ContainsFunc(objects, func(kind string) bool { return slices.Contains(want, kind) }) && !(e.Type == "item" && currency(e, objects)) {
		flag(novel.KindProblem(e.Type, objects[0]))
	}
	if e.Owner != "" && len(subjects) > 0 && !slices.Contains(subjects, "skill") {
		flag("owner on an event whose subject is no skill")
	}

	if e.Change != "" {
		for _, p := range formProblems(e, kinds) {
			flag(p)
		}
	}

	// A quote may be cut short or join passages that are apart in the
	// chapter, as long as the chapter holds every part of it.
	if text.Locate(e.Evidence) == nil {
		flag(novel.EvidenceProblem)
	}
	quote := textmatch.NewText(e.Evidence)
	if e.Source == "narration" && (quoted(quote.Norm, `"`) || quoted(quote.Norm, "'")) {
		flag(novel.QuotedProblem)
	}

	link := e.Object != "" && slices.Contains([]string{"class", "title", "quest", "skill", "item"}, e.Type)
	// A method that is itself the object, such as a book of recipes, is an
	// item that the subject has.
	if link && e.Type == "item" && e.Time == "now" && recipe.MatchString(quote.Norm) &&
		!made.MatchString(quote.Norm) && !recipe.MatchString(textmatch.Normalize(e.Object)) {
		flag(novel.RecipeProblem)
	}

	switch e.Type {
	case "stat":
		if len(e.Values) == 0 {
			flag("stat without values")
		}
	case "combat":
		if e.Object == "" {
			flag("combat without an opponent")
		} else if len(objects) == 1 && objects[0] == "place" {
			flag("opponent is a place")
		}
		var given []string
		for _, v := range e.Values {
			if textmatch.Normalize(v.Attribute) == "outcome" {
				given = append(given, v.Value)
			}
		}
		if len(given) != 1 || !slices.Contains(outcomes, given[0]) {
			flag("combat without one outcome of won, lost, draw or unresolved")
		}
	}

	levels := 0
	for _, v := range e.Values {
		attribute := textmatch.Normalize(v.Attribute)
		if e.Type == "combat" && attribute == "outcome" {
			continue
		}
		if strings.Contains(attribute, "level") {
			levels++
		}
		if link && !count(attribute) && attribute != textmatch.Normalize(e.Object) {
			flag(fmt.Sprintf("value %q on a link measures the %s, not the subject", v.Attribute, e.Type))
		}
		at, found := locate(quote, v.Value)
		switch {
		case found:
			if v.Amount() && !strings.HasPrefix(strings.TrimSpace(v.Value), "-") &&
				!reducing.MatchString(attribute) && takenAway(sentenceBefore(quote.Norm, at)) {
				flag(novel.SignProblem(v.Value))
			}
		case !step(v):
			flag(novel.ValueProblem(v.Value))
		}
	}
	if e.Type == "stat" && len(levelUp.FindAllString(quote.Norm, -1)) > levels {
		flag("level-up without a level value")
	}
	return problems
}

// currency reports whether the object of an item event is an amount of money.
// Money is no item to the prompt, and somebody still has it.
func currency(e novel.Event, objects []string) bool {
	return slices.Contains(objects, "other") && slices.ContainsFunc(e.Values, func(v novel.Value) bool { return count(textmatch.Normalize(v.Attribute)) })
}

// formProblems checks the fields that say what a tie, a comparison or a claim
// is. Results of older prompts have none of them, and no Change.
func formProblems(e novel.Event, kinds kindsOf) []string {
	var problems []string
	allowed := []string{"none"}
	if e.Object != "" && slices.Contains(novel.LinkTypes, e.Type) {
		allowed = tieChanges
		if e.Type == "quest" {
			allowed = questChanges
		}
	}
	if !slices.Contains(allowed, e.Change) {
		problems = append(problems, fmt.Sprintf("change %q on this event, want one of %s", e.Change, strings.Join(allowed, ", ")))
	}
	switch e.Type {
	case "affiliation", "status":
		if e.Label == "" {
			problems = append(problems, e.Type+" without a label")
		}
	case "comparison":
		if !slices.Contains(standings, e.Label) {
			problems = append(problems, "comparison without a label of "+strings.Join(standings, ", "))
		}
	}
	switch {
	case e.Source == "speech" && e.Speaker == "":
		problems = append(problems, "speech without a speaker")
	case e.Source == "speech" && !kinds.has(e.Speaker):
		problems = append(problems, "speaker not in entity list")
	case e.Source != "speech" && e.Speaker != "":
		problems = append(problems, "speaker on an event that is no speech")
	}
	return problems
}

// quoted reports whether s is one passage inside the quotation mark, with
// no words of the narrator before, after or in between.
func quoted(s, mark string) bool {
	s = strings.TrimRight(s, ".,!? ")
	return len(s) > 2 && strings.HasPrefix(s, mark) && strings.HasSuffix(s, mark) &&
		!strings.Contains(s[1:len(s)-1], " "+mark)
}

// takenAway reports whether the words before a value say that it is taken
// away.
func takenAway(before string) bool {
	word := reduction.FindAllStringIndex(before, -1)
	return len(word) > 0 && !turned.MatchString(before[word[len(word)-1][1]:])
}

// count reports whether attribute says how many of something there are,
// which is the one value that a link carries.
func count(attribute string) bool {
	return slices.Contains([]string{"quantity", "count", "amount", "number"}, attribute)
}

// step reports whether v is the change that a message states without a
// number, as in "[Your level has risen.]".
func step(v novel.Value) bool {
	value := strings.TrimSpace(v.Value)
	return v.Amount() && (value == "+1" || value == "-1")
}

// locate returns where quote holds value in one of the forms a chapter
// writes it in.
func locate(quote textmatch.Text, value string) (int, bool) {
	whole := textmatch.Span{End: len(quote.Norm)}
	for _, form := range textmatch.ValueForms(value) {
		if span, ok := quote.FindToken(form, whole, 0); ok {
			return span.Start, true
		}
	}
	return 0, false
}

// How far before a value the words that take it away are looked for.
const reductionReach = 80

// sentenceBefore returns the part of the sentence that precedes position at.
func sentenceBefore(s string, at int) string {
	s = s[max(0, at-reductionReach):at]
	if i := strings.LastIndexAny(s, "!?[]"); i >= 0 {
		s = s[i+1:]
	}
	if i := strings.LastIndex(s, ". "); i >= 0 {
		s = s[i+1:]
	}
	return s
}
