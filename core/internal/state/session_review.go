package state

import "github.com/Herrscherd/herrscher/core/internal/reviewloop"

// ReviewPosition returns the review position recorded on the session.
func (s Session) ReviewPosition() reviewloop.Position {
	return reviewloop.Position{
		Number:  s.ReviewNumber,
		Marks:   s.ReviewMarks,
		Own:     s.ReviewOwn,
		Pending: s.ReviewPending,
	}
}

// ReviewPositionOf returns the review position recorded on the named session, and false when there
// is no such session.
func (s *State) ReviewPositionOf(name string) (reviewloop.Position, bool) {
	session, ok := s.FindSession(name)
	return session.ReviewPosition(), ok
}

// CompareAndSetReviewPosition replaces the review position of the named session by next only when
// it still equals prev, in one step under the state lock. It restores prev and returns the error
// when the state cannot be saved, and reports false when the record no longer equals prev.
func (s *State) CompareAndSetReviewPosition(name string, prev, next reviewloop.Position) (bool, error) {
	return s.compareAndSetSession(
		name,
		func(session *Session) bool { return session.ReviewPosition().Equal(prev) },
		func(session *Session) { setSessionReviewPosition(session, next) },
		func(session *Session) { setSessionReviewPosition(session, prev) },
	)
}

func setSessionReviewPosition(session *Session, position reviewloop.Position) {
	session.ReviewNumber = position.Number
	session.ReviewMarks = position.Marks
	session.ReviewOwn = position.Own
	session.ReviewPending = position.Pending
}
