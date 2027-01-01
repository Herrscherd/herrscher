package forgecmd_test

import (
	"errors"
	"os/exec"
	"strings"
	"testing"
	"time"

	contractsforge "github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const preReviewAgent = "rin"

func preReviewRegistry(t *testing.T, st *state.State, client contractsforge.Forge, duo sessionforge.Duo, coord *reviewDelegate) *cli.Registry {
	t.Helper()
	sessionforgetest.RegisterForgeHost(t)
	needs := sessionforgetest.Needs(st, client)
	needs.Duo = func() sessionforge.Duo { return duo }
	cmd := commandNeeds(needs)
	cmd.Delegate = coord.delegate
	return mounted(t, cmd)
}

func duoBeforeOpen() sessionforge.Duo {
	return sessionforge.Duo{BeforePullRequest: true, Reviewer: preReviewAgent}
}

func openAs(t *testing.T, reg *cli.Registry, principal authz.Principal, flags ...string) error {
	t.Helper()
	ctx := authz.WithPrincipal(t.Context(), principal)
	_, err := dispatchText(ctx, reg, append([]string{"session", "pr", "open", "--name", "alpha", "--title", "Title"}, flags...))
	return err
}

func selfPrincipal() authz.Principal {
	return authz.Principal{ID: "alpha", Session: "alpha"}
}

func headOf(t *testing.T, dir string) string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "git", "-C", dir, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

func TestPreReviewStartsTheDefaultReviewerAndRefusesWhileItRuns(t *testing.T) {
	st := sessionforgetest.StateWith(t, &state.Session{Dir: sessionforgetest.Clone(t), Agent: "builder"})
	addReviewerSession(t, st)
	remote := &forgefake.Fake{Pull: forgefake.OpenPull(t)}
	coord := &reviewDelegate{reviewer: reviewerSession}
	reg := preReviewRegistry(t, st, remote, duoBeforeOpen(), coord)

	if err := openAs(t, reg, selfPrincipal()); !errors.Is(err, sessionforge.ErrReviewAwaited) {
		t.Fatalf("first open = %v, want the review awaited", err)
	}
	if err := openAs(t, reg, selfPrincipal()); !errors.Is(err, sessionforge.ErrReviewAwaited) {
		t.Fatalf("second open = %v, want the review still awaited", err)
	}
	if len(coord.requests) != 1 || coord.requests[0].ToAgent != preReviewAgent {
		t.Fatalf("delegations = %+v, want one to the default reviewer", coord.requests)
	}
	if len(remote.Opened) != 0 {
		t.Fatalf("forge opened %d pull requests while the review runs, want none", len(remote.Opened))
	}
}

func TestPreReviewReadsTheWorkAgainstTheBaseThatWasAsked(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.StateWith(t, &state.Session{Dir: dir, Agent: "builder"})
	addReviewerSession(t, st)
	coord := &reviewDelegate{reviewer: reviewerSession}
	reg := preReviewRegistry(t, st, &forgefake.Fake{}, duoBeforeOpen(), coord)

	if err := openAs(t, reg, selfPrincipal(), "--base", "release"); !errors.Is(err, sessionforge.ErrReviewAwaited) {
		t.Fatalf("open = %v, want the review awaited", err)
	}
	if len(coord.requests) != 1 {
		t.Fatalf("delegations = %d, want 1", len(coord.requests))
	}
	task := coord.requests[0].Task
	if !strings.Contains(task, "Base: release\n") || !strings.Contains(task, "Head commit: "+headOf(t, dir)+"\n") {
		t.Fatalf("brief = %q, want the asked base and the head commit", task)
	}
}

func TestPreReviewLetsTheOpenProceedOnceDecided(t *testing.T) {
	st := sessionforgetest.StateWith(t, &state.Session{Dir: sessionforgetest.Clone(t), Agent: "builder"})
	if err := st.SetAgentReview("alpha", &forge.AgentReview{Session: reviewerSession, Agent: preReviewAgent, Commit: "decided", State: forge.AgentReviewChanges, At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	remote := &forgefake.Fake{Pull: forgefake.OpenPull(t)}
	coord := &reviewDelegate{reviewer: reviewerSession}
	reg := preReviewRegistry(t, st, remote, duoBeforeOpen(), coord)

	if err := openAs(t, reg, selfPrincipal()); err != nil {
		t.Fatalf("open after a decided review = %v, want it to proceed", err)
	}
	if len(coord.requests) != 0 || len(remote.Opened) != 1 {
		t.Fatalf("delegations = %d, opened = %d, want none and one", len(coord.requests), len(remote.Opened))
	}
}

func TestPreReviewWaitsOnlyForTheSessionItself(t *testing.T) {
	st := sessionforgetest.StateWith(t, &state.Session{Dir: sessionforgetest.Clone(t), Agent: "builder"})
	remote := &forgefake.Fake{Pull: forgefake.OpenPull(t)}
	coord := &reviewDelegate{reviewer: reviewerSession}
	reg := preReviewRegistry(t, st, remote, duoBeforeOpen(), coord)

	if err := openAs(t, reg, authz.Principal{ID: authz.LocalPersonID}); err != nil {
		t.Fatalf("open by a person = %v, want it to proceed", err)
	}
	if len(coord.requests) != 0 {
		t.Fatalf("delegations = %d for a person's open, want none", len(coord.requests))
	}
}

func TestPreReviewIsSkippedWhenTheReviewerRunsTheSessionsAgent(t *testing.T) {
	st := sessionforgetest.StateWith(t, &state.Session{Dir: sessionforgetest.Clone(t), Agent: preReviewAgent})
	remote := &forgefake.Fake{Pull: forgefake.OpenPull(t)}
	coord := &reviewDelegate{reviewer: reviewerSession}
	reg := preReviewRegistry(t, st, remote, duoBeforeOpen(), coord)

	if err := openAs(t, reg, selfPrincipal()); err != nil {
		t.Fatalf("open by a session of the reviewer agent = %v, want it to proceed", err)
	}
	if len(coord.requests) != 0 {
		t.Fatalf("delegations = %d, want none", len(coord.requests))
	}
}

func TestPreReviewIsSkippedWithoutADefaultReviewer(t *testing.T) {
	st := sessionforgetest.StateWith(t, &state.Session{Dir: sessionforgetest.Clone(t), Agent: "builder"})
	coord := &reviewDelegate{reviewer: reviewerSession}
	reg := preReviewRegistry(t, st, &forgefake.Fake{Pull: forgefake.OpenPull(t)}, sessionforge.Duo{BeforePullRequest: true}, coord)

	if err := openAs(t, reg, selfPrincipal()); err != nil {
		t.Fatalf("open without a default reviewer = %v, want it to proceed", err)
	}
	if len(coord.requests) != 0 {
		t.Fatalf("delegations = %d, want none", len(coord.requests))
	}
}

func TestPreReviewIsSkippedForADelegatedSession(t *testing.T) {
	st := sessionforgetest.StateWith(t, &state.Session{Dir: sessionforgetest.Clone(t), Agent: "builder", Parent: "lead"})
	remote := &forgefake.Fake{Pull: forgefake.OpenPull(t)}
	coord := &reviewDelegate{reviewer: reviewerSession}
	reg := preReviewRegistry(t, st, remote, duoBeforeOpen(), coord)

	if err := openAs(t, reg, selfPrincipal()); err != nil {
		t.Fatalf("open of a delegated session = %v, want it to proceed", err)
	}
	if len(coord.requests) != 0 {
		t.Fatalf("delegations = %d, want none", len(coord.requests))
	}
}

func TestPreReviewStartFailureIsLoggedAndTheOpenProceeds(t *testing.T) {
	st := sessionforgetest.StateWith(t, &state.Session{Dir: sessionforgetest.Clone(t), Agent: "builder"})
	remote := &forgefake.Fake{Pull: forgefake.OpenPull(t)}
	coord := &reviewDelegate{err: errors.New("launch refused")}
	reg := preReviewRegistry(t, st, remote, duoBeforeOpen(), coord)

	if err := openAs(t, reg, selfPrincipal()); err != nil {
		t.Fatalf("open after a failed start = %v, want it to proceed", err)
	}
	if len(remote.Opened) != 1 {
		t.Fatalf("forge opened %d pull requests, want 1", len(remote.Opened))
	}
}

func TestVerdictBeforeThePullRequestHasNoNumber(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.StateWith(t, &state.Session{Dir: dir, Agent: "builder"})
	addReviewerSession(t, st)
	review := &forge.AgentReview{Session: reviewerSession, Incarnation: st.SessionIncarnation(reviewerSession), Agent: preReviewAgent, Commit: headOf(t, dir), State: forge.AgentReviewRunning, At: time.Now()}
	if err := st.SetAgentReview("alpha", review); err != nil {
		t.Fatal(err)
	}
	reg := preReviewRegistry(t, st, &forgefake.Fake{}, duoBeforeOpen(), &reviewDelegate{})

	ctx := authz.WithPrincipal(t.Context(), authz.Principal{ID: reviewerSession, Session: reviewerSession})
	text, err := dispatchText(ctx, reg, []string{"session", "pr", "verdict", "--name", reviewerSession, "--verdict", "approve", "--head", review.Commit, "--summary", "ok"})
	if err != nil {
		t.Fatalf("verdict before the pull request = %v, want it recorded", err)
	}
	if strings.Contains(text, "#0") || text == "" {
		t.Fatalf("verdict text = %q, want a line without a pull request number", text)
	}
	if got := sessionReview(st); got == nil || got.State != forge.AgentReviewApproved {
		t.Fatalf("review = %+v, want approved", got)
	}
}
