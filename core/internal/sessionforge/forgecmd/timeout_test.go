package forgecmd_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"

	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const prSilentForgeLimit = time.Second

type silentPRForge struct {
	contracts.Forge
}

func (silentPRForge) OpenPullRequest(ctx context.Context, _ contracts.PullRequestDraft) (contracts.PullRequest, error) {
	<-ctx.Done()
	return contracts.PullRequest{}, ctx.Err()
}

func (silentPRForge) PullRequest(ctx context.Context, _ contracts.PullRequestRef, _ contracts.Revision) (contracts.PullRequest, error) {
	<-ctx.Done()
	return contracts.PullRequest{}, ctx.Err()
}

func prRegistryWithSilentLimit(t *testing.T, st *state.State, client contracts.Forge) *cli.Registry {
	t.Helper()
	needs := sessionforgetest.Needs(st, client)
	needs.Limit = prSilentForgeLimit
	return deskRegistry(t, needs)
}

func TestPROpenGivesUpWhenTheForgeStaysSilent(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	reg := prRegistryWithSilentLimit(t, st, silentPRForge{})

	_, err := runPR(t, reg, "open", "--name", "alpha", "--title", "Titre", "--base", "master")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("open against a silent forge = %v, want the deadline", err)
	}
}

func TestPRStatusGivesUpWhenTheForgeStaysSilent(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	reg := prRegistryWithSilentLimit(t, st, silentPRForge{})

	_, err := runPR(t, reg, "status", "--name", "alpha")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("status against a silent forge = %v, want the deadline", err)
	}
}

func TestPRChecksGivesUpWhenTheForgeStaysSilent(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	reg := prRegistryWithSilentLimit(t, st, unansweredReadsForge{&forgefake.Fake{}})

	_, err := runPR(t, reg, "checks", "--name", "alpha")
	if errors.Is(err, errPRForgeUnbounded) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("checks against a silent forge = %v, want the deadline", err)
	}
}

func TestPRCommentsGivesUpWhenTheForgeStaysSilent(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	reg := prRegistryWithSilentLimit(t, st, unansweredReadsForge{&forgefake.Fake{}})

	_, err := runPR(t, reg, "comments", "--name", "alpha")
	if errors.Is(err, errPRForgeUnbounded) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("comments against a silent forge = %v, want the deadline", err)
	}
}

var errPRForgeUnbounded = errors.New("forge read was not bounded by the command limit")

const prUnboundedGuard = 5 * time.Second

type unansweredReadsForge struct {
	*forgefake.Fake
}

func (unansweredReadsForge) Checks(ctx context.Context, _ contracts.ForgeRepoRef, _ contracts.CommitSHA, _ contracts.PageRequest) (contracts.Page[contracts.Check], error) {
	return contracts.Page[contracts.Check]{}, waitForForgeRead(ctx)
}

func (unansweredReadsForge) ReviewThreads(ctx context.Context, _ contracts.PullRequestRef, _ contracts.PageRequest) (contracts.Page[contracts.ReviewThread], error) {
	return contracts.Page[contracts.ReviewThread]{}, waitForForgeRead(ctx)
}

func waitForForgeRead(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(prUnboundedGuard):
		return errPRForgeUnbounded
	}
}
