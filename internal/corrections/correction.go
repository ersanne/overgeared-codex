package corrections

import (
	"errors"

	"overgeared-codex/internal/novel"
)

// ErrGone is returned for an entity, event or correction that is not there.
var ErrGone = errors.New("it is not there any more")

// The parts of a Correction that say what it is about.
const (
	OfEvent  = "event"
	OfEntity = "entity"
)

// Correction is one correction as a list shows it.
type Correction struct {
	Chapter int
	// Of is OfEvent or OfEntity, and Number its place among those of the
	// chapter.
	Of     string
	Number int
	// ID is the number of the entity or event that it made, or 0.
	ID        int64
	WasEvent  *novel.Event
	NowEvent  *novel.Event
	WasEntity *novel.Entity
	NowEntity *novel.Entity
	Is        string
	Note      string
	// Stale is true if it fits nothing in the result any more.
	Stale bool
}

// Kept reports whether a person found the result right and changed nothing.
func (c Correction) Kept() bool {
	if c.WasEvent != nil && c.NowEvent != nil {
		return same(*c.WasEvent, *c.NowEvent)
	}
	return c.WasEntity != nil && c.NowEntity != nil && c.Is == "" && same(*c.WasEntity, *c.NowEntity)
}
