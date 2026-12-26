package state

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/localreview"
)

func newReviewedSession(t *testing.T) *State {
	t.Helper()
	st := newTestState(t)
	must(t, st.AddSessionInSlot(Session{Name: "main"}, nil))
	return st
}

func keepNote(notes localreview.Notes) (localreview.Notes, error) {
	return localreview.Notes{Comments: append(notes.Comments, localreview.Comment{ID: "c1"}), Numbered: notes.Numbered + 1}, nil
}

func TestChangedReviewNotesAreKeptWithTheirNumbering(t *testing.T) {
	st := newReviewedSession(t)
	found, err := st.ChangeReviewNotes("main", keepNote)
	must(t, err)
	sess, _ := st.FindSession("main")
	if !found || len(sess.LineComments) != 1 || sess.LineCommentSeq != 1 {
		t.Fatalf("found = %v, comments = %+v, numbered = %d; want the one comment, numbered 1", found, sess.LineComments, sess.LineCommentSeq)
	}
}

func TestARefusedReviewNoteChangesNothing(t *testing.T) {
	st := newReviewedSession(t)
	found, err := st.ChangeReviewNotes("main", func(notes localreview.Notes) (localreview.Notes, error) {
		changed, err := keepNote(notes)
		return changed, errors.Join(err, localreview.ErrLimit)
	})
	if !found || !errors.Is(err, localreview.ErrLimit) {
		t.Fatalf("found = %v, err = %v, want the refusal of a known session", found, err)
	}
	if sess, _ := st.FindSession("main"); len(sess.LineComments) != 0 || sess.LineCommentSeq != 0 {
		t.Fatalf("session keeps %+v after a refusal, want nothing", sess.LineComments)
	}
}

func TestAnUnknownSessionKeepsNoReview(t *testing.T) {
	st := newReviewedSession(t)
	if found, err := st.ChangeReviewNotes("ghost", keepNote); found || err != nil {
		t.Errorf("ChangeReviewNotes = %v, %v; want the session reported unknown", found, err)
	}
	if found, err := st.SetPreReview("ghost", localreview.PreReview{Commit: "abc123"}); found || err != nil {
		t.Errorf("SetPreReview = %v, %v; want the session reported unknown", found, err)
	}
}

func TestSetPreReviewRecordsTheCommit(t *testing.T) {
	st := newReviewedSession(t)
	found, err := st.SetPreReview("main", localreview.PreReview{Commit: "abc123"})
	must(t, err)
	sess, _ := st.FindSession("main")
	if !found || sess.PreReview == nil || sess.PreReview.Commit != "abc123" {
		t.Fatalf("found = %v, pre-review = %+v, want commit abc123", found, sess.PreReview)
	}
}
