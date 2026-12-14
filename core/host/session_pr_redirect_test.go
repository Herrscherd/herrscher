package host

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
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

func redirectPRs(t *testing.T, st *state.State, gate repositoryGate, opened *int) sessionPRs {
	t.Helper()
	return newSessionPRs(clitext.NewMessages(), fixedLanguage(i18n.English), st, gate, countingOpener(&fakePRForge{}, opened), sessionPRForgeLimit, &sessionNotices{}, nil)
}

func traceGit(t *testing.T) string {
	t.Helper()
	trace := filepath.Join(t.TempDir(), "trace")
	t.Setenv("GIT_TRACE", trace)
	return trace
}

func requireNoContact(t *testing.T, trace string) {
	t.Helper()
	log, err := os.ReadFile(trace)
	if err != nil {
		t.Fatalf("git trace not recorded: %v", err)
	}
	if !strings.Contains(string(log), "built-in: git") {
		t.Fatal("git trace records no command, so the no-contact proof is void")
	}
	for _, line := range strings.Split(string(log), "\n") {
		if strings.Contains(line, "ls-remote") || strings.Contains(line, "upload-pack") {
			t.Fatalf("a git command reached the redirected origin: %s", line)
		}
	}
}

func TestPullRequestBranchCheckRefusesARedirectedOriginBeforeAskingIt(t *testing.T) {
	for _, tc := range redirectCases() {
		t.Run(tc.name, func(t *testing.T) {
			dir, bare, decoy := redirectFixture(t)
			tc.setup(t, dir, bare, decoy)
			trace := traceGit(t)
			ctx := WithLocalOperator(t.Context())
			st := endState(t, filepath.Join(t.TempDir(), "state.json"), dir)
			repo, err := prOriginRepo(ctx, dir)
			if err != nil {
				t.Fatal(err)
			}
			credentials, err := coveringGate(t, prFixtureRepository).ForgeCredentials(ctx, connectorCallerOf(st, principalOf(ctx)), repo, contracts.EffectSend)
			if err != nil {
				t.Fatal(err)
			}
			_, err = endPRs(t, st, &sessionNotices{}).pushedBranch(ctx, i18n.English, dir, repo, credentials)
			if want := endText(t, clitext.SessionPRRedirected, nil); err == nil || err.Error() != want {
				t.Fatalf("pushedBranch through a redirected origin = %v, want %q", err, want)
			}
			requireNoContact(t, trace)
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
			gate := &recordingGate{inner: coveringGate(t, prFixtureRepository)}
			opened := 0
			_, err := redirectPRs(t, st, gate, &opened).endTarget(WithLocalOperator(t.Context()), "alpha")
			if want := endText(t, clitext.SessionPRRedirected, nil); err == nil || err.Error() != want {
				t.Fatalf("end through a redirected origin = %v, want %q", err, want)
			}
			if len(gate.calls) != 0 || opened != 0 {
				t.Fatalf("end through a redirected origin asked the gate %d times and opened the forge %d times, want 0 and 0", len(gate.calls), opened)
			}
		})
	}
}

func redirectRegistry(t *testing.T, st *state.State, gate repositoryGate, opened *int) *cli.Registry {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := addSessionPRVerbs(reg, clitext.NewMessages(), fixedLanguage(i18n.English), st, gate, countingOpener(&fakePRForge{}, opened), nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestPullRequestOpenRefusesARedirectedOriginBeforeAskingIt(t *testing.T) {
	for _, tc := range redirectCases() {
		t.Run(tc.name, func(t *testing.T) {
			dir, bare, decoy := redirectFixture(t)
			tc.setup(t, dir, bare, decoy)
			st := endState(t, filepath.Join(t.TempDir(), "state.json"), dir)
			gate := &recordingGate{inner: coveringGate(t, prFixtureRepository)}
			opened := 0
			_, err := runPR(t, redirectRegistry(t, st, gate, &opened), verbPROpen, "--name", "alpha", "--title", "Titre", "--base", "master")
			if want := endText(t, clitext.SessionPRRedirected, nil); err == nil || err.Error() != want {
				t.Fatalf("open through a redirected origin = %v, want %q", err, want)
			}
			if len(gate.calls) != 0 || opened != 0 {
				t.Fatalf("open through a redirected origin asked the gate %d times and opened the forge %d times, want 0 and 0", len(gate.calls), opened)
			}
		})
	}
}
