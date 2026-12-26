package sessionstore_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/localreview"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
)

func reviewsOver(t *testing.T, session state.Session) sessionstore.Reviews {
	t.Helper()
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(session, nil); err != nil {
		t.Fatal(err)
	}
	return sessionstore.Reviews{Store: st}
}

func TestAReviewIsReadBackAsItWasRecorded(t *testing.T) {
	reviews := reviewsOver(t, state.Session{Name: "alpha", Agent: "mei"})
	err := reviews.ChangeNotes("alpha", func(notes localreview.Notes) (localreview.Notes, error) {
		return localreview.Notes{Comments: append(notes.Comments, localreview.Comment{ID: "c1", Body: "a note"}), Numbered: 1}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := reviews.RecordPreReview("alpha", localreview.PreReview{Commit: "abc123"}); err != nil {
		t.Fatal(err)
	}
	reviews.Store.SetCheckRun("alpha", localreview.Check{Command: "make check", State: "passed"})

	reviewed, found := reviews.Reviewed("alpha")
	if !found || reviewed.Name != "alpha" || reviewed.Agent != "mei" {
		t.Fatalf("Reviewed = %+v, %v; want alpha worked by mei", reviewed, found)
	}
	if len(reviewed.Notes.Comments) != 1 || reviewed.Notes.Comments[0].Body != "a note" || reviewed.Notes.Numbered != 1 {
		t.Errorf("notes = %+v, want the one comment, numbered 1", reviewed.Notes)
	}
	if reviewed.PreReview == nil || reviewed.PreReview.Commit != "abc123" {
		t.Errorf("pre-review = %+v, want commit abc123", reviewed.PreReview)
	}
	if reviewed.Check == nil || reviewed.Check.State != "passed" {
		t.Errorf("check = %+v, want the passed one", reviewed.Check)
	}
}

func TestASessionThatRanNoCheckReportsNone(t *testing.T) {
	reviewed, found := reviewsOver(t, state.Session{Name: "alpha"}).Reviewed("alpha")
	if !found || reviewed.Check != nil || reviewed.PreReview != nil {
		t.Fatalf("Reviewed = %+v, %v; want neither check nor pre-review", reviewed, found)
	}
}

func TestTheReviewOfAnUnknownSessionIsRefusedByName(t *testing.T) {
	reviews := reviewsOver(t, state.Session{Name: "alpha"})
	if _, found := reviews.Reviewed("ghost"); found {
		t.Error("a session that is not recorded was found")
	}
	keep := func(notes localreview.Notes) (localreview.Notes, error) { return notes, nil }
	refusals := map[string]error{
		"a comment":    reviews.ChangeNotes("ghost", keep),
		"a pre-review": reviews.RecordPreReview("ghost", localreview.PreReview{}),
	}
	for what, err := range refusals {
		if unknown, named := errors.AsType[*localreview.UnknownSessionError](err); !named || unknown.Session != "ghost" {
			t.Errorf("%s: err = %v, want the session ghost named", what, err)
		}
	}
}
