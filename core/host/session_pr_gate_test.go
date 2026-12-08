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
	"github.com/Herrscherd/herrscher/core/forgeport"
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

func (g *recordingGate) AdmitRepository(ctx context.Context, caller connectors.Caller, repository string, effect contracts.Effect) (connectors.Instance, error) {
	g.calls = append(g.calls, gateCall{repository: repository, effect: effect})
	return g.inner.AdmitRepository(ctx, caller, repository, effect)
}

func coveringGate(t *testing.T, folders ...string) repositoryGate {
	t.Helper()
	fake := connectorstest.New(t, forgeport.KindGitHub)
	catalog := connectors.Open(t.TempDir(), forgeport.KindGitHub)
	instance := connectors.Instance{Name: "forge", Kind: connectorstest.KindPlain, Folders: folders}
	if err := catalog.Add(t.Context(), instance, nil, ""); err != nil {
		t.Fatalf("Add: %v", err)
	}
	return connectors.NewService(catalog, fake.Connector())
}

func countingOpener(client contracts.Forge, opened *int) forgeOpener {
	return func(context.Context, contracts.ForgeHost) (contracts.Forge, error) {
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
		{name: "open", args: []string{verbPROpen, "--name", "alpha", "--title", "T"}, effect: contracts.EffectSend},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := prFixtureRepo(t)
			st := prState(t, dir, "")
			if tc.recorded {
				if err := st.RecordPullRequest("alpha", state.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}); err != nil {
					t.Fatal(err)
				}
			}
			gate := &recordingGate{inner: coveringGate(t, prFixtureRepository)}
			opened := 0
			reg := newPRRegistryWithGate(t, st, gate, countingOpener(&fakePRForge{pullRequest: prNumbered(t)}, &opened))
			_, _ = runPR(t, reg, tc.args...)
			if len(gate.calls) != 1 {
				t.Fatalf("gate asked %d times, want once: %+v", len(gate.calls), gate.calls)
			}
			if gate.calls[0].repository != prFixtureRepository || gate.calls[0].effect != tc.effect {
				t.Fatalf("gate call = %+v, want %s with effect %s", gate.calls[0], prFixtureRepository, tc.effect)
			}
		})
	}
}

func TestPRVerbsRefusedWithoutACoveringConnection(t *testing.T) {
	for _, verb := range []string{verbPRStatus, verbPRShow} {
		t.Run(verb, func(t *testing.T) {
			dir := prFixtureRepo(t)
			st := prState(t, dir, "")
			if err := st.RecordPullRequest("alpha", state.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}); err != nil {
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
	if err := st.RecordPullRequest("alpha", state.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}); err != nil {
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
	gitIn(t.Context(), t, dir, "remote", "set-url", originRemote, "https://github.com/ACME/Widget.git")
	st := prState(t, dir, "")
	if err := st.RecordPullRequest("alpha", state.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}); err != nil {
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
	if err := st.RecordPullRequest("alpha", state.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}); err != nil {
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

func newPRRegistryWithGate(t *testing.T, st *state.State, gate repositoryGate, opener forgeOpener) *cli.Registry {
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
	gitIn(t.Context(), t, dir, "remote", "add", originRemote, prGitHubURL)
	return dir
}
