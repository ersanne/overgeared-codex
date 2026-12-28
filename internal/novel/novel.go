// Package novel holds what the extraction reports about the chapters of a
// novel, in the form in which it is stored.
package novel

// Output is what the model returns for one chapter. The request schema is
// derived from these types; the prompt of package extract says what each
// field means.
type Output struct {
	Entities []Entity `json:"entities"`
	Events   []Event  `json:"events"`
}

// Entity is something the chapter names. Names are kept as the chapter
// spells them: matching spellings across chapters is a later stage's job.
type Entity struct {
	Name string `json:"name"`
	// Named is false when the chapter gives the entity no name and Name is
	// the model's description of it.
	Named       bool     `json:"named"`
	Kind        string   `json:"kind" jsonschema:"enum=character,enum=monster,enum=item,enum=skill,enum=class,enum=title,enum=place,enum=faction,enum=quest,enum=other"`
	Aliases     []string `json:"aliases"`
	Description string   `json:"description"`
}

// Event is one fact the chapter states. It records what the text says, not
// what is true: statements from different chapters may contradict each other.
type Event struct {
	Type    string `json:"type" jsonschema:"enum=stat,enum=class,enum=title,enum=skill,enum=item,enum=quest,enum=combat,enum=comparison,enum=affiliation,enum=status,enum=lore"`
	Subject string `json:"subject"`
	Object  string `json:"object"`
	// Change says what happens to the tie between subject and object, if the
	// event states one. Results of older prompts lack it.
	Change string `json:"change" jsonschema:"enum=none,enum=has,enum=gains,enum=loses,enum=completes,enum=fails"`
	// Label is what the subject is to the object of an affiliation or a
	// comparison, or the state that a status event puts it in. Results of
	// older prompts lack it.
	Label string `json:"label"`
	// Owner is whose version of a skill the event describes, if its subject
	// is a skill. It is empty for what holds whoever has the skill.
	Owner  string  `json:"owner"`
	Values []Value `json:"values"`
	Source string  `json:"source" jsonschema:"enum=system,enum=narration,enum=speech"`
	// Speaker is who makes the claim, if the source is speech. Results of
	// older prompts lack it.
	Speaker string `json:"speaker"`
	Time    string `json:"time" jsonschema:"enum=now,enum=past,enum=hypothetical"`
	// Temporary names the passing state without which the fact does not
	// hold. It is empty for a fact that lasts.
	Temporary string `json:"temporary"`
	Summary   string `json:"summary"`
	Evidence  string `json:"evidence"`
}

// The kinds of a Value.
const (
	Absolute = "absolute"
	// Change is an amount by which the subject is different from then on.
	Change = "change"
	// Effect is an amount that an item, a skill or a hit gives or takes.
	Effect = "effect"
	// delta is what older prompts called both a change and an effect.
	delta = "delta"
)

// Value is one number or rating an event states, such as a level, a stat or
// the rating of an item. A status window gives one event with many values.
type Value struct {
	Attribute string `json:"attribute"`
	Value     string `json:"value"`
	Kind      string `json:"kind" jsonschema:"enum=absolute,enum=change,enum=effect"`
}

// Amount reports whether the value is an amount that is added or taken away,
// and not what the attribute is.
func (v Value) Amount() bool { return v.Kind == Change || v.Kind == Effect || v.Kind == delta }

// Word says how an amount is shown beside its attribute. It is empty for a
// value that the attribute has.
func (v Value) Word() string {
	switch v.Kind {
	case Change, delta:
		return "change"
	case Effect:
		return "effect"
	}
	return ""
}

// What the fields of an Entity, an Event and a Value can hold, in the order in
// which a person picks from them. The schema tags say the same.
var (
	EntityKinds = []string{"character", "monster", "item", "skill", "class", "title", "place", "faction", "quest", "other"}
	EventTypes  = []string{"stat", "class", "title", "skill", "item", "quest", "combat", "comparison", "affiliation", "status", "lore"}
	Changes     = []string{"none", "has", "gains", "loses", "completes", "fails"}
	Sources     = []string{"system", "narration", "speech"}
	Times       = []string{"now", "past", "hypothetical"}
	ValueKinds  = []string{Absolute, Change, Effect}
)

// LinkTypes are the types of events that tie a subject to what it has or
// belongs to, in the order in which they are shown.
var LinkTypes = []string{"class", "title", "affiliation", "quest", "skill", "item"}

// Extraction is the stored result for one chapter.
type Extraction struct {
	Chapter int `json:"chapter"`
	// Model is the model that answered, which differs from the requested
	// one when the request fell back to another model.
	Model  string `json:"model"`
	Effort string `json:"effort"`
	// Prompt identifies the system prompt the result was made with.
	Prompt string `json:"prompt"`
	// Previous tells whether the model saw the ending of the previous chapter.
	Previous bool `json:"previous"`
	// Filled tells whether the model was asked again about the lines that its
	// first answer left out.
	Filled   bool            `json:"filled,omitempty"`
	Usage    Usage           `json:"usage"`
	Entities []CheckedEntity `json:"entities"`
	Events   []CheckedEvent  `json:"events"`
}

// Usage counts the tokens of one request.
type Usage struct {
	Input      int64 `json:"input"`
	CacheWrite int64 `json:"cache_write"`
	CacheRead  int64 `json:"cache_read"`
	Output     int64 `json:"output"`
}

// Add adds the tokens of another request.
func (u *Usage) Add(o Usage) {
	u.Input += o.Input
	u.CacheWrite += o.CacheWrite
	u.CacheRead += o.CacheRead
	u.Output += o.Output
}

// CheckedEntity is an entity with what the checks found wrong with it.
type CheckedEntity struct {
	Entity
	Problems []string `json:"problems,omitempty"`
	Mark
	// Is is the name of the entity that a person says this is, and IsKind its
	// kind. They are empty if the name of the entity tells.
	Is     string `json:"is,omitempty"`
	IsKind string `json:"is_kind,omitempty"`
}

// CheckedEvent is an event with what the checks found wrong with it.
type CheckedEvent struct {
	Event
	Problems []string `json:"problems,omitempty"`
	Mark
}

// Mark says what a person did to an entity or an event. The stored result of
// a run carries none: package corrections sets them.
type Mark struct {
	// Corrected is true for what a person changed or added, and Added only
	// for the latter.
	Corrected bool `json:"corrected,omitempty"`
	Added     bool `json:"added,omitempty"`
	// Dropped is true for what a person took out. It keeps its place, so that
	// the others keep their numbers.
	Dropped bool `json:"dropped,omitempty"`
}

// Flagged counts the entities and events with problems.
func (x Extraction) Flagged() int {
	n := 0
	for _, e := range x.Entities {
		if len(e.Problems) > 0 {
			n++
		}
	}
	for _, e := range x.Events {
		if len(e.Problems) > 0 {
			n++
		}
	}
	return n
}
