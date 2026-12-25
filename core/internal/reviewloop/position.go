package reviewloop

import (
	"maps"
	"slices"
)

// Position is how far the review threads of a session's pull request were handed to its
// agent: the number of that request, the mark of each thread, the replies the session posted and
// the replies it still waits to see on the forge.
type Position struct {
	Number  int
	Marks   map[string]Mark
	Own     []Own
	Pending []Pending
}

// ForRequest returns the position as it applies to pull request number: the marks and replies of
// another request do not apply, so they are left empty.
func (p Position) ForRequest(number int) Position {
	if p.Number == number {
		return p
	}
	return Position{Number: number}
}

// Equal reports whether two positions name the same request and hold the same marks and replies.
func (p Position) Equal(other Position) bool {
	return p.Number == other.Number &&
		maps.EqualFunc(p.Marks, other.Marks, Mark.Equal) &&
		slices.EqualFunc(p.Own, other.Own, Own.Equal) &&
		slices.EqualFunc(p.Pending, other.Pending, Pending.Equal)
}
