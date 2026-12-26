package host

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func reviewRegistry(t *testing.T, st *state.State) *cli.Registry {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	messages := clitext.NewMessages()
	lang := fixedLanguage(i18n.English)
	node := contracts.Family(name(nsSession), contracts.RoleOperator,
		sessionChangesVerb(name, messages, lang, st),
		sessionPreReviewVerb(name, messages, lang, st),
		sessionCommentGroup(name, messages, lang, st),
	).Stewards(contracts.SessionAll)
	if err := errors.Join(append(failures, reg.MountNative(node))...); err != nil {
		t.Fatal(err)
	}
	return reg
}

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
	st := sessionforgetest.State(t, changesFixtureRepo(t), "")
	reg := reviewRegistry(t, st)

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
	st := sessionforgetest.State(t, changesFixtureRepo(t), "")
	reg := reviewRegistry(t, st)

	_, err := runSessionVerb(t, reg, "comment", "add", "--name=alpha", "--path=../escape.go", "--line=1", "--body=nope")
	if err == nil {
		t.Fatal("a path leaving the repository was accepted")
	}
	if sess, _ := st.FindSession("alpha"); len(sess.LineComments) != 0 {
		t.Fatalf("refused comment was kept: %+v", sess.LineComments)
	}
}

func TestSessionChangesOmitsReviewFieldsWhenEmpty(t *testing.T) {
	st := sessionforgetest.State(t, changesFixtureRepo(t), "")
	fields := changesJSON(t, reviewRegistry(t, st))

	for _, key := range []string{"notes", "threads", "preReview"} {
		if _, present := fields[key]; present {
			t.Errorf("%q present on an empty session: %s", key, fields[key])
		}
	}
}

func TestSessionChangesShowsOpenAgentNotesAndPersonThreads(t *testing.T) {
	st := sessionforgetest.State(t, changesFixtureRepo(t), "")
	if _, err := st.AddLineComment("alpha", state.LineAuthor{Name: "worker", Agent: true}, "frame.go", 1, "agent note", time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddLineComment("alpha", state.LineAuthor{Name: "bob"}, "frame.go", 2, "person thread", time.Now()); err != nil {
		t.Fatal(err)
	}
	fields := changesJSON(t, reviewRegistry(t, st))

	if notes := string(fields["notes"]); !strings.Contains(notes, `"agent":"worker"`) || !strings.Contains(notes, "agent note") {
		t.Fatalf("notes = %s", notes)
	}
	if threads := string(fields["threads"]); !strings.Contains(threads, "person thread") || strings.Contains(threads, "agent note") {
		t.Fatalf("threads = %s", threads)
	}
}

func TestPreReviewShowsOnlyWhileTheRecordedCommitIsHead(t *testing.T) {
	dir := changesFixtureRepo(t)
	st := sessionforgetest.State(t, dir, "")
	reg := reviewRegistry(t, st)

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

func TestSessionCommentListIsAnEmptyArrayWhenNothingWasWritten(t *testing.T) {
	st := sessionforgetest.State(t, changesFixtureRepo(t), "")
	out, err := runSessionVerb(t, reviewRegistry(t, st), "comment", "list", "--name=alpha", "--json")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"comments":[]`) {
		t.Fatalf("comments on an empty session = %s, want an empty array", out)
	}
}

func TestAgentCommentIsSignedWithItsAgentAndOnlyItsOwnSession(t *testing.T) {
	st := sessionforgetest.State(t, changesFixtureRepo(t), "")
	sess, ok := st.FindSession("alpha")
	if !ok {
		t.Fatal("fixture session alpha is missing")
	}

	own, err := lineAuthorFor(authz.WithPrincipal(t.Context(), authz.SessionPrincipal("alpha")), sess)
	if err != nil {
		t.Fatal(err)
	}
	if !own.Agent || own.Name != sess.Name {
		t.Fatalf("agent author = %+v, want the agent of alpha", own)
	}

	_, err = lineAuthorFor(authz.WithPrincipal(t.Context(), authz.SessionPrincipal("beta")), sess)
	if !errors.Is(err, errSessionCommentOther) {
		t.Fatalf("another session wrote on alpha: got %v, want errSessionCommentOther", err)
	}
}

func TestPreReviewCarriesTheLastCheckUntilItIsCleared(t *testing.T) {
	st := sessionforgetest.State(t, changesFixtureRepo(t), "")
	reg := reviewRegistry(t, st)
	st.SetCheckRun("alpha", state.CheckRun{Command: "make check", State: "running"})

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
