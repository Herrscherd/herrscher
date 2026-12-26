package sessionforge_test

import (
	"context"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func retiringDesk(t *testing.T, retired *[]string) (*sessionforge.Desk, *announcer) {
	t.Helper()
	st := sessionforgetest.State(t, t.TempDir(), "")
	if err := st.RecordPullRequest(sessionforgetest.Session, pullRequestIn(forgefake.Number, contracts.PullRequestOpen)); err != nil {
		t.Fatal(err)
	}
	return retiringDeskOver(st, retired)
}

func retiringDeskOver(st *state.State, retired *[]string) (*sessionforge.Desk, *announcer) {
	listener := &announcer{opened: true}
	needs := sessionforgetest.Needs(st, &forgefake.Fake{})
	needs.Announcer = listener
	needs.Retire = func(_ context.Context, session string) error {
		*retired = append(*retired, session)
		return nil
	}
	return sessionforge.NewDesk(needs), listener
}

func TestMergedPullRequestRetiresTheSessionOnceAfterItsEndIsClaimed(t *testing.T) {
	var retired []string
	desk, _ := retiringDesk(t, &retired)

	for range 2 {
		if err := desk.Record(sessionforgetest.Session, pullRequestIn(forgefake.Number, contracts.PullRequestMerged)); err != nil {
			t.Fatal(err)
		}
	}
	if want := []string{sessionforgetest.Session}; !slices.Equal(retired, want) {
		t.Fatalf("retired = %v, want %v", retired, want)
	}
}

func TestClosedPullRequestRetiresNothing(t *testing.T) {
	var retired []string
	desk, listener := retiringDesk(t, &retired)

	if err := desk.Record(sessionforgetest.Session, pullRequestIn(forgefake.Number, contracts.PullRequestClosed)); err != nil {
		t.Fatal(err)
	}
	requireOneEndAnnounced(t, listener, contracts.CodeSessionPRClosed)
	if len(retired) != 0 {
		t.Fatalf("a pull request closed without merge retired %v", retired)
	}
}
