package host

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/forge"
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
	gitIn(ctx, t, dir, "remote", "add", originRemote, forgefake.URL)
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
			gitIn(t.Context(), t, dir, "config", "url."+decoy+".pushInsteadOf", forgefake.URL)
		}},
		{"insteadOf", func(t *testing.T, dir, _, decoy string) {
			t.Helper()
			gitIn(t.Context(), t, dir, "config", "url."+decoy+".insteadOf", forgefake.URL)
		}},
	}
}

func redirectPRs(t *testing.T, st *state.State, gate repositoryGate, opened *int) sessionPRs {
	t.Helper()
	return newSessionPRs(clitext.NewMessages(), fixedLanguage(i18n.English), st, gate, countingOpener(&forgefake.Fake{}, opened), sessionPRForgeLimit, &sessionNotices{}, nil)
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

func TestPullRequestEndRefusesARedirectedOriginBeforeAskingIt(t *testing.T) {
	for _, tc := range redirectCases() {
		t.Run(tc.name, func(t *testing.T) {
			dir, bare, decoy := redirectFixture(t)
			tc.setup(t, dir, bare, decoy)
			trace := traceGit(t)
			st := endState(t, filepath.Join(t.TempDir(), "state.json"), dir)
			if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestMerged}); err != nil {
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
			requireNoContact(t, trace)
		})
	}
}

func redirectRegistry(t *testing.T, st *state.State, gate repositoryGate, opened *int) *cli.Registry {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := addSessionPRVerbs(reg, clitext.NewMessages(), fixedLanguage(i18n.English), st, gate, countingOpener(&forgefake.Fake{}, opened), nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	return reg
}

type redirectedVerb struct {
	name     string
	verb     string
	args     []string
	recorded bool
}

func redirectedVerbs() []redirectedVerb {
	return []redirectedVerb{
		{name: "open", verb: verbPROpen, args: []string{"--title", "Titre", "--base", "master"}},
		{name: "status", verb: verbPRStatus, recorded: true},
		{name: "checks", verb: verbPRChecks, recorded: true},
		{name: "comments", verb: verbPRComments, recorded: true},
		{name: "reply", verb: verbPRReply, args: []string{"--thread", "t", "--body", "b"}, recorded: true},
		{name: "show", verb: verbPRShow, recorded: true},
	}
}

func TestPullRequestVerbsRefuseARedirectedOriginBeforeAskingIt(t *testing.T) {
	for _, verb := range redirectedVerbs() {
		for _, tc := range redirectCases() {
			t.Run(verb.name+"/"+tc.name, func(t *testing.T) {
				requireRedirectedVerbRefused(t, verb, tc)
			})
		}
	}
}

func requireRedirectedVerbRefused(t *testing.T, verb redirectedVerb, tc redirectCase) {
	t.Helper()
	dir, bare, decoy := redirectFixture(t)
	tc.setup(t, dir, bare, decoy)
	trace := traceGit(t)
	st := endState(t, filepath.Join(t.TempDir(), "state.json"), dir)
	if verb.recorded {
		if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestOpen}); err != nil {
			t.Fatal(err)
		}
	}
	gate := &recordingGate{inner: coveringGate(t, prFixtureRepository)}
	opened := 0
	args := append([]string{verb.verb, "--name", "alpha"}, verb.args...)
	_, err := runPR(t, redirectRegistry(t, st, gate, &opened), args...)
	if want := endText(t, clitext.SessionPRRedirected, nil); err == nil || err.Error() != want {
		t.Fatalf("%s through a redirected origin = %v, want %q", verb.name, err, want)
	}
	if len(gate.calls) != 0 || opened != 0 {
		t.Fatalf("%s through a redirected origin asked the gate %d times and opened the forge %d times, want 0 and 0", verb.name, len(gate.calls), opened)
	}
	requireNoContact(t, trace)
}
