package state

import "github.com/Herrscherd/herrscher/core/internal/localreview"

// ChangeReviewNotes keeps what change makes of the comments the session name keeps on its lines, and reports whether that
// session is recorded. The state is locked while change runs, so change must not call it.
func (s *State) ChangeReviewNotes(name string, change func(notes localreview.Notes) (localreview.Notes, error)) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, found := s.sessionIndexLocked(name)
	if !found {
		return false, nil
	}
	sess := &s.Sessions[idx]
	previous := localreview.Notes{Comments: sess.LineComments, Numbered: sess.LineCommentSeq}
	changed, err := change(previous)
	if err != nil {
		return true, err
	}
	sess.LineComments, sess.LineCommentSeq = changed.Comments, changed.Numbered
	if saveErr := s.saveLocked(); saveErr != nil {
		sess.LineComments, sess.LineCommentSeq = previous.Comments, previous.Numbered
		return true, saveErr
	}
	return true, nil
}

// SetPreReview stores the review the session name recorded before its pull request, replacing the last one, and reports whether
// that session is recorded.
func (s *State) SetPreReview(name string, review localreview.PreReview) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, found := s.sessionIndexLocked(name)
	if !found {
		return false, nil
	}
	sess := &s.Sessions[idx]
	previous := sess.PreReview
	sess.PreReview = &review
	if saveErr := s.saveLocked(); saveErr != nil {
		sess.PreReview = previous
		return true, saveErr
	}
	return true, nil
}
