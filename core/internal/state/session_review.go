package state

import (
	"maps"
	"slices"

	"github.com/Herrscherd/herrscher/core/internal/reviewloop"
)

// ReviewPosition is how far the review threads of a session's pull request were handed to its
// agent: the number of that request, the mark of each thread, the replies the session posted and
// the replies it still waits to see on the forge.
type ReviewPosition struct {
	Number  int
	Marks   map[string]reviewloop.Mark
	Own     []reviewloop.Own
	Pending []reviewloop.Pending
}

// ReviewPosition returns the review position recorded on the session.
func (s Session) ReviewPosition() ReviewPosition {
	return ReviewPosition{
		Number:  s.ReviewNumber,
		Marks:   s.ReviewMarks,
		Own:     s.ReviewOwn,
		Pending: s.ReviewPending,
	}
}

// ForRequest returns the position as it applies to pull request number: the marks and replies of
// another request do not apply, so they are left empty.
func (p ReviewPosition) ForRequest(number int) ReviewPosition {
	if p.Number == number {
		return p
	}
	return ReviewPosition{Number: number}
}

// Equal reports whether two positions name the same request and hold the same marks and replies.
func (p ReviewPosition) Equal(other ReviewPosition) bool {
	return p.Number == other.Number &&
		maps.EqualFunc(p.Marks, other.Marks, reviewloop.Mark.Equal) &&
		slices.EqualFunc(p.Own, other.Own, reviewloop.Own.Equal) &&
		slices.EqualFunc(p.Pending, other.Pending, reviewloop.Pending.Equal)
}

// CompareAndSetReviewPosition replaces the review position of the named session by next only when
// it still equals prev, in one step under the state lock. It restores prev and returns the error
// when the state cannot be saved, and reports false when the record no longer equals prev.
func (s *State) CompareAndSetReviewPosition(name string, prev, next ReviewPosition) (bool, error) {
	return s.compareAndSetSession(
		name,
		func(session *Session) bool { return session.ReviewPosition().Equal(prev) },
		func(session *Session) { setSessionReviewPosition(session, next) },
		func(session *Session) { setSessionReviewPosition(session, prev) },
	)
}

func setSessionReviewPosition(session *Session, position ReviewPosition) {
	session.ReviewNumber = position.Number
	session.ReviewMarks = position.Marks
	session.ReviewOwn = position.Own
	session.ReviewPending = position.Pending
}
