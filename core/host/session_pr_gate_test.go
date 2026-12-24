package host

import (
	"context"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const prFixtureRepository = "acme/widget"

type gateCall struct {
	repository string
	effect     contracts.Effect
}

type recordingGate struct {
	inner repositoryGate
	calls []gateCall
}

func (g *recordingGate) ForgeCredentials(ctx context.Context, caller connectors.Caller, repo contracts.ForgeRepoRef, effect contracts.Effect) (contracts.ForgeCredentials, error) {
	g.calls = append(g.calls, gateCall{repository: repo.Namespace() + "/" + repo.Name(), effect: effect})
	return g.inner.ForgeCredentials(ctx, caller, repo, effect)
}

func coveringGate(t *testing.T, folders ...string) repositoryGate {
	t.Helper()
	fake := connectorstest.New(t, testForgeKind)
	fake.UseKeyedHost("forge.example.test")
	catalog := connectors.Open(t.TempDir(), testForgeKind)
	instance := connectors.Instance{Name: "forge", Kind: connectorstest.KindKeyed, Folders: folders}
	if err := catalog.Add(t.Context(), instance, map[string]string{"secret": "gh-test-token"}, "secret"); err != nil {
		t.Fatalf("Add: %v", err)
	}
	return connectors.NewService(catalog, fake.Connector())
}

func requireSingleGateCall(t *testing.T, calls []gateCall, effect contracts.Effect) {
	t.Helper()
	if len(calls) != 1 {
		t.Fatalf("gate asked %d times, want once: %+v", len(calls), calls)
	}
	if calls[0].repository != prFixtureRepository || calls[0].effect != effect {
		t.Fatalf("gate call = %+v, want %s with effect %s", calls[0], prFixtureRepository, effect)
	}
}

func countingOpener(client contracts.Forge, opened *int) sessionOpener {
	return func(context.Context, contracts.ForgeHost, contracts.ForgeCredentials) (contracts.Forge, error) {
		*opened++
		return client, nil
	}
}

func TestPRVerbsAskTheGateForTheEffectTheyNeed(t *testing.T) {
	cases := []struct {
		name     string
		args     []string
		recorded bool
		effect   contracts.Effect
	}{
		{name: "status", args: []string{verbPRStatus, "--name", "alpha"}, recorded: true, effect: contracts.EffectRead},
		{name: "show", args: []string{verbPRShow, "--name", "alpha"}, recorded: true, effect: contracts.EffectRead},
		{name: "checks", args: []string{verbPRChecks, "--name", "alpha"}, recorded: true, effect: contracts.EffectRead},
		{name: "comments", args: []string{verbPRComments, "--name", "alpha"}, recorded: true, effect: contracts.EffectRead},
		{name: "reply", args: []string{verbPRReply, "--name", "alpha", "--thread", "t", "--body", "b"}, recorded: true, effect: contracts.EffectWrite},
		{name: "ready", args: []string{verbPRReady, "--name", "alpha"}, recorded: true, effect: contracts.EffectWrite},
		{name: "resolve", args: []string{verbPRResolve, "--name", "alpha", "--thread", "t"}, recorded: true, effect: contracts.EffectWrite},
		{name: "comment-line", args: []string{verbPRCommentLine, "--name", "alpha", "--path", "a.go", "--line", "3", "--body", "b"}, recorded: true, effect: contracts.EffectWrite},
		{name: "open", args: []string{verbPROpen, "--name", "alpha", "--title", "T"}, effect: contracts.EffectSend},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := prFixtureRepo(t)
			st := prState(t, dir, "")
			if tc.recorded {
				if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen, HeadSHA: verdictRecordedHead}); err != nil {
					t.Fatal(err)
				}
			}
			gate := &recordingGate{inner: coveringGate(t, prFixtureRepository)}
			opened := 0
			reg := newPRRegistryWithGate(t, st, gate, countingOpener(&fakePRForge{pullRequest: prNumbered(t)}, &opened))
			if _, err := runPR(t, reg, tc.args...); err != nil {
				t.Logf("%s after the gate: %v", tc.name, err)
			}
			requireSingleGateCall(t, gate.calls, tc.effect)
		})
	}
}

func TestIssueVerbsAskTheGateForTheEffectTheyNeed(t *testing.T) {
	cases := []struct {
		name   string
		args   []string
		effect contracts.Effect
	}{
		{name: "list", args: []string{verbIssueList, "--name", "alpha"}, effect: contracts.EffectRead},
		{name: "show", args: []string{verbIssueShow, "--name", "alpha", "--number", "7"}, effect: contracts.EffectRead},
		{name: "open", args: []string{verbIssueOpen, "--name", "alpha", "--title", "T"}, effect: contracts.EffectSend},
		{name: "comment", args: []string{verbIssueComment, "--name", "alpha", "--number", "7", "--body", "b"}, effect: contracts.EffectSend},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := prFixtureRepo(t)
			st := prState(t, dir, "")
			gate := &recordingGate{inner: coveringGate(t, prFixtureRepository)}
			opened := 0
			reg := newPRRegistryWithGate(t, st, gate, countingOpener(&fakePRForge{pullRequest: prNumbered(t)}, &opened))
			if _, err := reg.Dispatch(t.Context(), append([]string{nsSession, verbIssue}, tc.args...)); err != nil {
				t.Logf("%s after the gate: %v", tc.name, err)
			}
			requireSingleGateCall(t, gate.calls, tc.effect)
		})
	}
}

func TestPRVerbsRefusedWithoutACoveringConnection(t *testing.T) {
	for _, verb := range []string{verbPRStatus, verbPRShow} {
		t.Run(verb, func(t *testing.T) {
			dir := prFixtureRepo(t)
			st := prState(t, dir, "")
			if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}); err != nil {
				t.Fatal(err)
			}
			opened := 0
			reg := newPRRegistryWithGate(t, st, closedRepositoryGate{}, countingOpener(&fakePRForge{pullRequest: prNumbered(t)}, &opened))

			if _, err := runPR(t, reg, verb, "--name", "alpha"); err == nil {
				t.Fatalf("%s succeeded without a connection covering the repository, want a refusal for the operator too", verb)
			}
			if opened != 0 {
				t.Fatalf("forge opened %d times behind a refused repository, want 0", opened)
			}
		})
	}
}

func TestPRVerbsRefuseAnotherRepository(t *testing.T) {
	dir := prFixtureRepo(t)
	st := prState(t, dir, "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	opened := 0
	reg := newPRRegistryWithGate(t, st, coveringGate(t, "acme/other"), countingOpener(&fakePRForge{pullRequest: prNumbered(t)}, &opened))

	if _, err := runPR(t, reg, verbPRStatus, "--name", "alpha"); err == nil {
		t.Fatal("status succeeded on a repository no connection covers")
	}
	if opened != 0 {
		t.Fatalf("forge opened %d times for a repository no connection covers, want 0", opened)
	}
}

func TestPRVerbsMatchTheRepositoryCaseInsensitively(t *testing.T) {
	dir := prFixtureRepo(t)
	gitIn(t.Context(), t, dir, "remote", "set-url", originRemote, "https://forge.example.test/ACME/Widget.git")
	st := prState(t, dir, "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	opened := 0
	reg := newPRRegistryWithGate(t, st, coveringGate(t, prFixtureRepository), countingOpener(&fakePRForge{pullRequest: prNumbered(t)}, &opened))

	if _, err := runPR(t, reg, verbPRStatus, "--name", "alpha"); err != nil {
		t.Fatalf("status on ACME/Widget under a connection for acme/widget: %v", err)
	}
	if opened != 1 {
		t.Fatalf("forge opened %d times, want 1", opened)
	}
}

func TestPRVerbsRefuseAFolderThatEscapesItsRepository(t *testing.T) {
	dir := prFixtureRepo(t)
	st := prState(t, dir, "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	opened := 0
	reg := newPRRegistryWithGate(t, st, coveringGate(t, "acme/widget/../other"), countingOpener(&fakePRForge{pullRequest: prNumbered(t)}, &opened))

	if _, err := runPR(t, reg, verbPRStatus, "--name", "alpha"); err == nil || strings.Contains(err.Error(), "other") {
		t.Fatalf("status with an escaping folder = %v, want a refusal that does not echo the folder", err)
	}
	if opened != 0 {
		t.Fatalf("forge opened %d times through an escaping folder, want 0", opened)
	}
}

func (f *fakePRForge) Issues(context.Context, contracts.ForgeRepoRef, contracts.IssueQuery, contracts.PageRequest) (contracts.Page[contracts.Issue], error) {
	return contracts.Page[contracts.Issue]{}, nil
}

func (f *fakePRForge) Issue(context.Context, contracts.IssueRef) (contracts.Issue, error) {
	return contracts.Issue{}, nil
}

func (f *fakePRForge) OpenIssue(context.Context, contracts.IssueDraft) (contracts.Issue, error) {
	return contracts.Issue{}, nil
}

func (f *fakePRForge) CommentOnIssue(context.Context, contracts.IssueRef, string) error {
	return nil
}

func newPRRegistryWithGate(t *testing.T, st *state.State, gate repositoryGate, opener sessionOpener) *cli.Registry {
	t.Helper()
	registerTestForgeHost(t)
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := addSessionPRVerbs(reg, clitext.NewMessages(), fixedLanguage(i18n.English), st, gate, opener, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	return reg
}

func originedRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	gitIn(t.Context(), t, dir, "init", "-q", "-b", "master")
	gitIn(t.Context(), t, dir, "remote", "add", originRemote, prForgeURL)
	return dir
}
