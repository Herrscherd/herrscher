package host

import (
	"os"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func redirectFixture(t *testing.T) (string, string, string) {
	t.Helper()
	ctx := t.Context()
	root := t.TempDir()
	bare := filepath.Join(root, "bare.git")
	decoy := filepath.Join(root, "decoy.git")
	dir := filepath.Join(root, "work")
	gitIn(ctx, t, root, "init", "-q", "--bare", bare)
	gitIn(ctx, t, root, "init", "-q", "--bare", decoy)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn(ctx, t, dir, "init", "-q", "-b", "master")
	commitFrame(t, dir, "v1\n")
	gitIn(ctx, t, dir, "remote", "add", originRemote, prForgeURL)
	gitIn(ctx, t, dir, "push", "-q", bare, "HEAD:refs/heads/master")
	gitIn(ctx, t, dir, "push", "-q", decoy, "HEAD:refs/heads/master")
	return dir, bare, decoy
}

type redirectCase struct {
	name  string
	setup func(t *testing.T, dir, bare, decoy string)
}

func redirectCases() []redirectCase {
	return []redirectCase{
		{"pushurl", func(t *testing.T, dir, bare, _ string) {
			t.Helper()
			routeForgeGlobally(t, bare)
			gitIn(t.Context(), t, dir, "config", "remote."+originRemote+".pushurl", bare)
		}},
		{"pushInsteadOf", func(t *testing.T, dir, bare, decoy string) {
			t.Helper()
			routeForgeGlobally(t, bare)
			gitIn(t.Context(), t, dir, "config", "url."+decoy+".pushInsteadOf", prForgeURL)
		}},
		{"insteadOf", func(t *testing.T, dir, _, decoy string) {
			t.Helper()
			gitIn(t.Context(), t, dir, "config", "url."+decoy+".insteadOf", prForgeURL)
		}},
	}
}

func TestPullRequestBranchCheckRefusesARedirectedOriginBeforeAskingIt(t *testing.T) {
	for _, tc := range redirectCases() {
		t.Run(tc.name, func(t *testing.T) {
			dir, bare, decoy := redirectFixture(t)
			tc.setup(t, dir, bare, decoy)
			st := endState(t, filepath.Join(t.TempDir(), "state.json"), dir)
			repo, err := prOriginRepo(t.Context(), dir)
			if err != nil {
				t.Fatal(err)
			}
			_, err = endPRs(t, st, &sessionNotices{}).pushedBranch(t.Context(), i18n.English, dir, repo, nil)
			if want := endText(t, clitext.SessionPRRedirected, nil); err == nil || err.Error() != want {
				t.Fatalf("pushedBranch through a redirected origin = %v, want %q", err, want)
			}
		})
	}
}

func TestPullRequestEndRefusesARedirectedOriginBeforeAskingIt(t *testing.T) {
	for _, tc := range redirectCases() {
		t.Run(tc.name, func(t *testing.T) {
			dir, bare, decoy := redirectFixture(t)
			tc.setup(t, dir, bare, decoy)
			st := endState(t, filepath.Join(t.TempDir(), "state.json"), dir)
			if err := st.RecordPullRequest("alpha", state.PullRequestRecord{Number: prTestNumber, State: contracts.PullRequestMerged}); err != nil {
				t.Fatal(err)
			}
			_, err := endPRs(t, st, &sessionNotices{}).endTarget(t.Context(), "alpha")
			if want := endText(t, clitext.SessionPRRedirected, nil); err == nil || err.Error() != want {
				t.Fatalf("end through a redirected origin = %v, want %q", err, want)
			}
		})
	}
}
