package host

import (
	"bytes"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit/sessiongittest"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

func checkoutsRegistry(t *testing.T, st *state.State) *cli.Registry {
	t.Helper()
	options := Options{Runtime: testRuntime(t), StatePath: filepath.Join(t.TempDir(), "state.json"), DefaultCmd: "banyan"}
	sup := supervisor.NewSupervisor(t.Context(), "/nonexistent/herrscher", testRuntime(t), nil)
	reg, _, err := buildTestRegistry(t.Context(), options, st, sup, testApprovals(t), newSessionTable(clitext.NewMessages(), nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestTheGitVerbsReadTheCheckoutOfTheRecordedSessionAndLeaveItsRecordAlone(t *testing.T) {
	st := sessionforgetest.StateWith(t, &state.Session{Dir: sessiongittest.Edited(t), Base: "main"})
	reg := checkoutsRegistry(t, st)
	before, _ := st.FindSession("alpha")

	for _, verb := range []string{"git", "changes", "commits", "files"} {
		res, err := reg.Dispatch(WithLocalOperator(t.Context()), []string{nsSession, verb, "--name=alpha", "--json"})
		if err != nil {
			t.Fatalf("session %s: %v", verb, err)
		}
		out, err := renderResult(res, true)
		if err != nil || !json.Valid([]byte(out)) {
			t.Fatalf("session %s answered %q, %v; want JSON", verb, out, err)
		}
	}
	if after, _ := st.FindSession("alpha"); !sameRecord(t, before, after) {
		t.Fatalf("session changed:\nbefore %+v\nafter  %+v", before, after)
	}
}

func TestTheGitVerbsRefuseASessionThatIsNotRecorded(t *testing.T) {
	reg := checkoutsRegistry(t, sessionforgetest.State(t, t.TempDir(), ""))
	argvs := [][]string{{"git"}, {"changes"}, {"commits"}, {"files"}, {"push"}, {"commit", "--message=change", "--all"}, {"revert", "--path=frame.go", "--hash=abc"}}
	for _, argv := range argvs {
		_, err := reg.Dispatch(WithLocalOperator(t.Context()), append([]string{nsSession, argv[0], "--name=ghost"}, argv[1:]...))
		if _, found := errors.AsType[*roster.NotFoundError](err); !found {
			t.Errorf("session %s: err = %v, want roster.NotFoundError", argv[0], err)
		}
	}
}

func TestSessionCommitsRefusesAMemberOnAnotherPersonsSession(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "release", Person: "person-chat:sam"}}, map[string]string{"chat:alex": "member"})
	h := authzHubOver(t, st, checkoutsRegistry(t, st))

	_, err := h.authorize(contracts.WithPrincipal(t.Context(), "chat:alex"), []string{nsSession, "commits", "--name", "release"})
	var denied *admission.DeniedError
	if !errors.As(err, &denied) || denied.Refusal.Kind != authz.RefusalOtherPerson {
		t.Fatalf("err = %v, want a refusal because the session belongs to another person", err)
	}
}

func sameRecord(t *testing.T, before, after state.Session) bool {
	t.Helper()
	wanted, err := json.Marshal(before)
	if err != nil {
		t.Fatal(err)
	}
	got, err := json.Marshal(after)
	if err != nil {
		t.Fatal(err)
	}
	return bytes.Equal(wanted, got)
}
