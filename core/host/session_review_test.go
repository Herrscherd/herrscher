package host

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/localreview"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit/sessiongittest"
)

func runSessionVerb(t *testing.T, reg *cli.Registry, args ...string) (string, error) {
	t.Helper()
	argv := append([]string{nsSession}, args...)
	res, err := reg.Dispatch(WithLocalOperator(t.Context()), argv)
	if err != nil {
		return "", err
	}
	return renderResult(res, reg.WantsJSON(argv))
}

func changesJSON(t *testing.T, reg *cli.Registry) map[string]json.RawMessage {
	t.Helper()
	out, err := runSessionVerb(t, reg, "changes", "--name=alpha", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	err = json.Unmarshal([]byte(out), &fields)
	if err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	return fields
}

func TestSessionCommentAddThenListShowsTheNote(t *testing.T) {
	st := sessionforgetest.State(t, sessiongittest.Edited(t), "")
	reg := checkoutsRegistry(t, st)

	if _, err := runSessionVerb(t, reg, "comment", "add", "--name=alpha", "--path=frame.go", "--line=2", "--body=check this"); err != nil {
		t.Fatal(err)
	}
	out, err := runSessionVerb(t, reg, "comment", "list", "--name=alpha", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var view struct {
		Comments []struct {
			Path string `json:"path"`
			Line int    `json:"line"`
			Body string `json:"body"`
		} `json:"comments"`
	}
	err = json.Unmarshal([]byte(out), &view)
	if err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if len(view.Comments) != 1 || view.Comments[0].Path != "frame.go" || view.Comments[0].Line != 2 || view.Comments[0].Body != "check this" {
		t.Fatalf("comments = %+v", view.Comments)
	}
}

func TestSessionCommentRefusesAPathOutsideTheRepository(t *testing.T) {
	st := sessionforgetest.State(t, sessiongittest.Edited(t), "")
	reg := checkoutsRegistry(t, st)

	_, err := runSessionVerb(t, reg, "comment", "add", "--name=alpha", "--path=../escape.go", "--line=1", "--body=nope")
	if err == nil {
		t.Fatal("a path leaving the repository was accepted")
	}
	if sess, _ := st.FindSession("alpha"); len(sess.LineComments) != 0 {
		t.Fatalf("refused comment was kept: %+v", sess.LineComments)
	}
}

func TestSessionChangesOmitsReviewFieldsWhenEmpty(t *testing.T) {
	st := sessionforgetest.State(t, sessiongittest.Edited(t), "")
	fields := changesJSON(t, checkoutsRegistry(t, st))

	for _, key := range []string{"notes", "threads", "preReview"} {
		if _, present := fields[key]; present {
			t.Errorf("%q present on an empty session: %s", key, fields[key])
		}
	}
}

func TestPreReviewShowsOnlyWhileTheRecordedCommitIsHead(t *testing.T) {
	dir := sessiongittest.Edited(t)
	st := sessionforgetest.State(t, dir, "")
	reg := checkoutsRegistry(t, st)

	if _, err := runSessionVerb(t, reg, "pre-review", "--name=alpha", "--axes=bugs=0,quality=1"); err != nil {
		t.Fatal(err)
	}
	if got := string(changesJSON(t, reg)["preReview"]); !strings.Contains(got, `"axis":"bugs","blocking":0`) {
		t.Fatalf("preReview = %s, want the recorded axes", got)
	}

	sessionforgetest.Commit(t, dir, "v4\n")
	if _, present := changesJSON(t, reg)["preReview"]; present {
		t.Fatal("preReview still shown after HEAD moved past the recorded commit")
	}
}

func TestPreReviewCarriesTheLastCheckUntilItIsCleared(t *testing.T) {
	st := sessionforgetest.State(t, sessiongittest.Edited(t), "")
	reg := checkoutsRegistry(t, st)
	st.SetCheckRun("alpha", localreview.Check{Command: "make check", State: "running"})

	got := string(changesJSON(t, reg)["preReview"])
	if !strings.Contains(got, `"check":{"command":"make check","state":"running"}`) {
		t.Fatalf("preReview = %s, want the running check", got)
	}
	if strings.Contains(got, `"axes"`) {
		t.Fatalf("preReview = %s, axes present without a recorded review", got)
	}

	st.ClearCheckRun("alpha")
	if _, present := changesJSON(t, reg)["preReview"]; present {
		t.Fatal("preReview still shown after the check was cleared")
	}
}
