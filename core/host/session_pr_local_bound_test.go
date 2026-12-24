package host

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const blockingGateFallback = 20 * time.Second

type blockingRepositoryGate struct{}

func (blockingRepositoryGate) ForgeCredentials(ctx context.Context, _ connectors.Caller, _ contracts.ForgeRepoRef, _ contracts.Effect) (contracts.ForgeCredentials, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(blockingGateFallback):
		return nil, errors.New("the repository gate ran past its bound")
	}
}

func prRegistryWithBlockingGate(t *testing.T, st *state.State) *cli.Registry {
	t.Helper()
	registerTestForgeHost(t)
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountForgeAndVerbs(reg, newSessionPRs(clitext.NewMessages(), fixedLanguage(i18n.English), st, blockingRepositoryGate{}, prForgeOpener(silentPRForge{}), prSilentForgeLimit, nil, nil)); err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestPRStatusGivesUpWhenItsLocalWorkStaysBlocked(t *testing.T) {
	dir := prFixtureRepo(t)
	st := prState(t, dir, "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	reg := prRegistryWithBlockingGate(t, st)

	_, err := runPR(t, reg, verbPRStatus, "--name", "alpha")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("status with a blocked repository gate = %v, want the deadline", err)
	}
	assertRetryLater(t, err)
}

func assertRetryLater(t *testing.T, err error) {
	t.Helper()
	want := renderedNote(t, i18n.English, clitext.SessionPRTimedOutLater, nil)
	if err.Error() != want {
		t.Fatalf("blocked read reports %q, want %q", err.Error(), want)
	}
}

func TestPRShowGivesUpWhenItsLocalWorkStaysBlocked(t *testing.T) {
	dir := prFixtureRepo(t)
	st := prState(t, dir, "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	reg := prRegistryWithBlockingGate(t, st)

	_, err := runPR(t, reg, verbPRShow, "--name", "alpha")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("show with a blocked repository gate = %v, want the deadline", err)
	}
	assertRetryLater(t, err)
}
