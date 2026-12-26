package sessionstore

import (
	"github.com/Herrscherd/herrscher/core/internal/localreview"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

// Reviews reads and records the review each session of Store keeps before a forge holds it.
type Reviews struct {
	Store *state.State
}

// Reviewed returns what the session named name knows of its own review.
func (r Reviews) Reviewed(name string) (localreview.Session, bool) {
	recorded, found := r.Store.FindSession(name)
	if !found {
		return localreview.Session{}, false
	}
	reviewed := localreview.Session{
		Name:      recorded.Name,
		Agent:     recorded.Agent,
		Notes:     localreview.Notes{Comments: recorded.LineComments, Numbered: recorded.LineCommentSeq},
		PreReview: recorded.PreReview,
	}
	if check, ran := r.Store.CheckRunOf(recorded.Name); ran {
		reviewed.Check = &check
	}
	return reviewed, true
}

// ChangeNotes keeps what change makes of the comments of the session named name.
func (r Reviews) ChangeNotes(name string, change func(localreview.Notes) (localreview.Notes, error)) error {
	found, err := r.Store.ChangeReviewNotes(name, change)
	return reviewedOr(name, found, err)
}

// RecordPreReview keeps the axes the session named name read its own work along.
func (r Reviews) RecordPreReview(name string, review localreview.PreReview) error {
	found, err := r.Store.SetPreReview(name, review)
	return reviewedOr(name, found, err)
}

func reviewedOr(name string, found bool, err error) error {
	if err != nil || found {
		return err
	}
	return &localreview.UnknownSessionError{Session: name}
}
