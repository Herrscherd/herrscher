package forgecmd_test

import (
	"context"
	"errors"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	contractsforge "github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const blockingGateFallback = 20 * time.Second

func blockingCredentials(ctx context.Context, _ contractsforge.RepoRef, _ contracts.Effect) (contractsforge.Credentials, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(blockingGateFallback):
		return nil, errors.New("the repository gate ran past its bound")
	}
}

func TestPRStatusGivesUpWhenItsLocalWorkStaysBlocked(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	reg := prRegistryWithBlockingGate(t, st)

	_, err := runPR(t, reg, "status", "--name", "alpha")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("status with a blocked repository gate = %v, want the deadline", err)
	}
	assertRetryLater(t, err)
}

func prRegistryWithBlockingGate(t *testing.T, st *state.State) *cli.Registry {
	t.Helper()
	needs := sessionforgetest.Needs(st, silentPRForge{})
	needs.Credentials = blockingCredentials
	needs.Limit = prSilentForgeLimit
	return deskRegistry(t, needs)
}

func assertRetryLater(t *testing.T, err error) {
	t.Helper()
	want := englishText(t, clitext.SessionPRTimedOutLater, nil)
	if err.Error() != want {
		t.Fatalf("blocked read reports %q, want %q", err.Error(), want)
	}
}

func TestPRShowGivesUpWhenItsLocalWorkStaysBlocked(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	reg := prRegistryWithBlockingGate(t, st)

	_, err := runPR(t, reg, "show", "--name", "alpha")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("show with a blocked repository gate = %v, want the deadline", err)
	}
	assertRetryLater(t, err)
}
