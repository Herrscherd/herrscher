package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	contractsforge "github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func watchedState(t *testing.T) *state.State {
	t.Helper()
	return sessionforgetest.StateWith(t, &state.Session{PullRequest: forgefake.Number, PullRequestState: contracts.PullRequestOpen})
}

func acceptingSeed(tasks *[]string) func(session, task string) bool {
	return func(_, task string) bool {
		*tasks = append(*tasks, task)
		return true
	}
}

func TestARedPullRequestNudgesItsSessionAndTellsTheFleet(t *testing.T) {
	notices, got := recordedNotices()
	client := &forgefake.Fake{CheckPages: [][]contractsforge.Check{{forgefake.FailingWithJob(t, "unit")}}}
	st := watchedState(t)
	pull := forgefake.PullAt(t, "1", contracts.ChecksFailed)
	if err := st.RefreshPullRequest(sessionforgetest.Session, forge.NewPullRequestRecord(forgefake.Number, pull)); err != nil {
		t.Fatal(err)
	}
	var tasks []string
	loop := newCILoop(clitext.NewMessages(), fixedLanguage(i18n.English), st, notices, acceptingSeed(&tasks), func(string, contracts.Notice) bool { return true })

	loop.Observe(t.Context(), sessionforgetest.Session, client, pull)

	if len(tasks) != 1 {
		t.Fatalf("nudges = %d after a red read, want 1", len(tasks))
	}
	if len(*got) != 1 || (*got)[0].Code != contracts.CodeSessionChecksRed {
		t.Fatalf("notices = %+v, want one that says the checks are red", *got)
	}
	requireFleetNotices(t, *got)
}

func TestReviewAuthorsSettingReachesTheTrust(t *testing.T) {
	t.Setenv(envReviewAuthors, "carol, Dan")
	trust := reviewTrust()
	listed := contractsforge.ReviewComment{Author: contractsforge.Actor{Login: "carol", Association: contractsforge.AssociationCollaborator}, Body: "x"}
	unlisted := contractsforge.ReviewComment{Author: contractsforge.Actor{Login: "eve", Association: contractsforge.AssociationCollaborator}, Body: "x"}
	if !trust.Trusts(listed) {
		t.Fatal("a collaborator named in HERRSCHER_REVIEW_AUTHORS is refused")
	}
	if trust.Trusts(unlisted) {
		t.Fatal("a collaborator not named in HERRSCHER_REVIEW_AUTHORS is accepted")
	}
}

func TestReviewAuthorsReachTheAgentOnlyWhenListed(t *testing.T) {
	cases := []struct {
		name   string
		listed string
		want   int
	}{
		{name: "listed collaborator", listed: "carol", want: 1},
		{name: "unlisted collaborator", listed: "dan", want: 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(envReviewAuthors, tc.listed)
			st := watchedState(t)
			var tasks []string
			loop := newReviewLoop(clitext.NewMessages(), fixedLanguage(i18n.English), st, acceptingSeed(&tasks))
			client := &forgefake.Fake{ThreadPages: [][]contractsforge.ReviewThread{{collaboratorThread("carol")}}}

			loop.Observe(t.Context(), sessionforgetest.Session, client, forgefake.PullRef(t))

			if len(tasks) != tc.want {
				t.Fatalf("messages = %d, want %d", len(tasks), tc.want)
			}
		})
	}
}

func collaboratorThread(login string) contractsforge.ReviewThread {
	return contractsforge.ReviewThread{ID: "t2", Path: "main.go", Line: 9, Comments: []contractsforge.ReviewComment{{
		Author: contractsforge.Actor{Login: login, Association: contractsforge.AssociationCollaborator},
		Body:   "please rename",
	}}}
}
