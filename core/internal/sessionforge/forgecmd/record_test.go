package forgecmd_test

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
)

const pullURL = "https://forge.example.test/acme/widget/pull/42"

func TestPROpenRecordsTheWholePullRequest(t *testing.T) {
	st := sessionforgetest.State(t, sessionforgetest.Clone(t), "")
	pullRequest := forgefake.OpenPull(t)
	pullRequest.Draft = true
	pullRequest.URL = pullURL
	reg := prRegistry(t, st, &forgefake.Fake{Pull: pullRequest})

	if _, err := runPR(t, reg, "open", "--name", "alpha", "--title", "Titre"); err != nil {
		t.Fatalf("open: %v", err)
	}
	sess, _ := st.FindSession("alpha")
	want := forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestOpen, Draft: true, URL: pullURL}
	if got := sess.PullRequestRecord(); got != want {
		t.Fatalf("recorded pull request = %+v, want %+v", got, want)
	}
}

func TestPRStatusRefreshesTheRecordedState(t *testing.T) {
	st := sessionforgetest.State(t, sessionforgetest.Clone(t), "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestOpen, Draft: true, URL: "https://forge.example.test/acme/widget/pull/1"}); err != nil {
		t.Fatal(err)
	}
	merged := forgefake.OpenPull(t)
	merged.State = contracts.PullRequestMerged
	merged.URL = pullURL
	reg := prRegistry(t, st, &forgefake.Fake{Pull: merged})

	if _, err := runPR(t, reg, "status", "--name", "alpha"); err != nil {
		t.Fatalf("status: %v", err)
	}
	sess, _ := st.FindSession("alpha")
	want := forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestMerged, Draft: false, URL: pullURL}
	if got := sess.PullRequestRecord(); got != want {
		t.Fatalf("refreshed pull request = %+v, want %+v", got, want)
	}
}
