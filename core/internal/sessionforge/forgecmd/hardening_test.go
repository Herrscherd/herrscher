package forgecmd_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	contractsforge "github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const prTestSecret = "zqtk_hardeningsecret0123456789"

type fixedPRCredentials struct {
	token contractsforge.Token
}

func (c fixedPRCredentials) Token(context.Context, contracts.ForgeHost) (contractsforge.Token, error) {
	return c.token, nil
}

func (c fixedPRCredentials) Invalidate(context.Context, contracts.ForgeHost) {}

type blockingOpenForge struct {
	*forgefake.Fake

	calls   atomic.Int32
	entered chan struct{}
	release chan struct{}
}

func (f *blockingOpenForge) OpenPullRequest(ctx context.Context, draft contractsforge.PullRequestDraft) (contractsforge.PullRequest, error) {
	if f.calls.Add(1) == 1 {
		f.entered <- struct{}{}
		<-f.release
	}
	return f.Fake.OpenPullRequest(ctx, draft)
}

func prRegistryWithToken(t *testing.T, st *state.State, client contractsforge.Forge, token contractsforge.Token) *cli.Registry {
	t.Helper()
	needs := sessionforgetest.Needs(st, client)
	needs.Credentials = func(context.Context, contractsforge.RepoRef, contracts.Effect) (contractsforge.Credentials, error) {
		return fixedPRCredentials{token: token}, nil
	}
	return deskRegistry(t, needs)
}

func TestPRVerbsRefuseARemoteSession(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.StateWith(t, &state.Session{Dir: dir, Host: "vps"})
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	remote := &forgefake.Fake{Pull: forgefake.OpenPull(t)}
	reg := prRegistry(t, st, remote)

	for _, args := range [][]string{
		{"open", "--name", "alpha", "--title", "Titre"},
		{"status", "--name", "alpha"},
		{"checks", "--name", "alpha"},
		{"comments", "--name", "alpha"},
	} {
		_, err := runPR(t, reg, args...)
		if !errors.Is(err, sessionforge.ErrRemote) {
			t.Fatalf("%s on a remote session = %v, want sessionforge.ErrRemote", args[0], err)
		}
	}
	if len(remote.Opened) != 0 {
		t.Fatalf("a remote session opened %d pull requests, want none", len(remote.Opened))
	}
}

func TestPROpenReportsAPullRequestThatCouldNotBeRecorded(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	stateDir := filepath.Join(t.TempDir(), "state")
	if err := os.Mkdir(stateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	st, err := state.LoadState(filepath.Join(stateDir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "alpha", ChannelID: "chan-alpha", Dir: dir}, nil); err != nil {
		t.Fatal(err)
	}
	if err = os.RemoveAll(stateDir); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(stateDir, []byte("blocker"), 0o600); err != nil {
		t.Fatal(err)
	}
	remote := &forgefake.Fake{Pull: forgefake.OpenPull(t)}
	reg := prRegistry(t, st, remote)

	_, err = runPR(t, reg, "open", "--name", "alpha", "--title", "Titre")
	if err == nil {
		t.Fatal("open reported success although the pull request was not recorded")
	}
	if len(remote.Opened) != 1 {
		t.Fatalf("forge opened %d pull requests, want 1", len(remote.Opened))
	}
	for _, want := range []string{"#42", "https://forge.example.test/acme/widget/pull/42", "alpha"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q does not name %q: the pull request exists and the user must find it", err, want)
		}
	}
	if got, _ := st.FindSession("alpha"); got.PullRequest != 0 {
		t.Fatalf("session holds pull request %d after a failed record, want none", got.PullRequest)
	}
}

func TestPROpenReleasesItsReservationWhenOpeningFails(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	remote := &forgefake.Fake{OpenErr: contractsforge.ErrUnauthorized}
	reg := prRegistry(t, st, remote)

	_, err := runPR(t, reg, "open", "--name", "alpha", "--title", "Titre")
	if !errors.Is(err, contractsforge.ErrUnauthorized) {
		t.Fatalf("first open = %v, want the forge refusal", err)
	}
	remote.OpenErr = nil
	remote.Pull = forgefake.OpenPull(t)
	if _, err := runPR(t, reg, "open", "--name", "alpha", "--title", "Titre"); err != nil {
		t.Fatalf("second open after a failed one = %v, want the reservation released", err)
	}
}

func TestPROpenRefusesASecondOpenWhileTheFirstIsInFlight(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	remote := &blockingOpenForge{
		Fake:    &forgefake.Fake{Pull: forgefake.OpenPull(t)},
		entered: make(chan struct{}, 1),
		release: make(chan struct{}),
	}
	reg := prRegistry(t, st, remote)

	done := make(chan error, 1)
	go func() {
		_, err := runPR(t, reg, "open", "--name", "alpha", "--title", "Titre")
		done <- err
	}()
	select {
	case <-remote.entered:
	case err := <-done:
		t.Fatalf("first open ended without reaching the forge: %v", err)
	}

	_, err := runPR(t, reg, "open", "--name", "alpha", "--title", "Titre")
	if !errors.Is(err, forge.ErrPullRequestOpening) {
		t.Fatalf("second open while the first is in flight = %v, want forge.ErrPullRequestOpening", err)
	}
	close(remote.release)
	if err := <-done; err != nil {
		t.Fatalf("first open = %v", err)
	}
	if calls := remote.calls.Load(); calls != 1 {
		t.Fatalf("forge was asked to open %d times, want 1", calls)
	}
}

func TestPROpenWithoutAnOriginHeadNamesTheBaseFlag(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	sessionforgetest.Git(t, dir, "symbolic-ref", "--delete", "refs/remotes/origin/HEAD")
	st := sessionforgetest.State(t, dir, "")
	reg := prRegistry(t, st, &forgefake.Fake{Pull: forgefake.OpenPull(t)})

	_, err := runPR(t, reg, "open", "--name", "alpha", "--title", "Titre")
	if !errors.Is(err, sessionforge.ErrNoBase) {
		t.Fatalf("open without origin/HEAD = %v, want sessionforge.ErrNoBase", err)
	}
	if !strings.Contains(err.Error(), "--base") {
		t.Fatalf("error %q does not tell the operator to pass --base", err)
	}
}

func TestPRVerbsKeepTheTokenOutOfOutputAndErrors(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "beta", ChannelID: "chan-beta", Dir: dir}, nil); err != nil {
		t.Fatal(err)
	}
	token, err := contractsforge.NewToken(prTestSecret, "bot", contractsforge.TokenSourceEnv)
	if err != nil {
		t.Fatal(err)
	}
	remote := &forgefake.Fake{Pull: forgefake.OpenPull(t)}
	reg := prRegistryWithToken(t, st, remote, token)

	var seen []string
	for _, args := range [][]string{
		{"open", "--name", "alpha", "--title", "Titre", "--json"},
		{"status", "--name", "alpha", "--json"},
		{"checks", "--name", "alpha", "--json"},
		{"comments", "--name", "alpha", "--json"},
	} {
		out, runErr := runPR(t, reg, args...)
		seen = append(seen, out)
		if runErr != nil {
			seen = append(seen, runErr.Error())
		}
	}
	remote.OpenErr = contractsforge.ErrUnauthorized
	_, err = runPR(t, reg, "open", "--name", "beta", "--title", "Titre")
	if !errors.Is(err, contractsforge.ErrUnauthorized) {
		t.Fatalf("open refused by the forge = %v, want forge.ErrUnauthorized", err)
	}
	seen = append(seen, err.Error())
	remote.PullErr = contractsforge.ErrUnauthorized
	out, err := runPR(t, reg, "status", "--name", "alpha", "--json")
	if !errors.Is(err, contractsforge.ErrUnauthorized) {
		t.Fatalf("status refused by the forge = %v, want forge.ErrUnauthorized", err)
	}
	seen = append(seen, out, err.Error())
	for _, text := range seen {
		if strings.Contains(text, prTestSecret) || strings.Contains(text, base64.StdEncoding.EncodeToString([]byte(prTestSecret))) {
			t.Fatalf("output or error %q carries the token", text)
		}
	}
}

func TestPRGitCarriesTheTokenInTheEnvironmentNotOnArgv(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(t.TempDir(), "git.log")
	shim := "#!/bin/sh\n{ printf 'ARGV'; for a in \"$@\"; do printf ' %s' \"$a\"; done; printf '\\n'; env | grep '^GIT_'; } >> '" + logPath + "'\nexec '" + realGit + "' \"$@\"\n"
	shimDir := t.TempDir()
	if err = os.WriteFile(filepath.Join(shimDir, "git"), []byte(shim), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", shimDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	st := sessionforgetest.State(t, dir, "")
	token, err := contractsforge.NewToken(prTestSecret, "bot", contractsforge.TokenSourceEnv)
	if err != nil {
		t.Fatal(err)
	}
	reg := prRegistryWithToken(t, st, &forgefake.Fake{Pull: forgefake.OpenPull(t)}, token)
	if _, err = runPR(t, reg, "open", "--name", "alpha", "--title", "Titre"); err != nil {
		t.Fatalf("open: %v", err)
	}

	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	log := string(raw)
	if !strings.Contains(log, "ARGV ") || !strings.Contains(log, " ls-remote ") {
		t.Fatalf("shim log %q does not show the ls-remote call", log)
	}
	if strings.Contains(log, prTestSecret) {
		t.Fatal("the raw token reached the git log")
	}
	for _, line := range strings.Split(log, "\n") {
		if strings.HasPrefix(line, "ARGV") && strings.Contains(line, base64.StdEncoding.EncodeToString([]byte(prTestSecret))) {
			t.Fatalf("argv carries the encoded token: %q", line)
		}
	}
	if !strings.Contains(log, "GIT_TERMINAL_PROMPT=0") {
		t.Fatalf("git ran without GIT_TERMINAL_PROMPT=0: %q", log)
	}
	if !strings.Contains(log, "=Authorization: Basic ") {
		t.Fatalf("git ran without the credential header in its environment: %q", log)
	}
}

func TestPRStatusJSONCarriesEveryField(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	reg := prRegistry(t, st, &forgefake.Fake{Pull: forgefake.OpenPull(t)})

	out, err := runPR(t, reg, "status", "--name", "alpha", "--json")
	if err != nil {
		t.Fatalf("status --json: %v", err)
	}
	var view statusJSON
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("status --json %q does not decode: %v", out, err)
	}
	want := statusJSON{
		Number: forgefake.Number,
		Title:  "Titre",
		URL:    "https://forge.example.test/acme/widget/pull/42",
		State:  contracts.PullRequestOpen.String(),
		Merge:  contractsforge.MergeStateUnknown.String(),
		Head:   "feat",
		Base:   "master",
	}
	if view.Number != want.Number || view.Title != want.Title || view.URL != want.URL || view.State != want.State || view.Merge != want.Merge || view.Head != want.Head || view.Base != want.Base {
		t.Fatalf("status = %+v, want %+v", view, want)
	}
}

func TestPRStatusInFrenchTranslatesTheWords(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "fr")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	pullRequest := forgefake.OpenPull(t)
	pullRequest.Merge = contractsforge.MergeStateClean
	reg := prRegistry(t, st, &forgefake.Fake{Pull: pullRequest})

	out, err := runPR(t, reg, "status", "--name", "alpha")
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	for _, want := range []string{"ouverte", "propre"} {
		if !strings.Contains(out, want) {
			t.Fatalf("status in French %q does not contain %q", out, want)
		}
	}
	if strings.Contains(out, contracts.PullRequestOpen.String()) {
		t.Fatalf("status in French %q still shows the English state", out)
	}
}

func TestPRChecksInFrenchTranslatesTheConclusions(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "fr")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	remote := &forgefake.Fake{
		Pull: forgefake.OpenPull(t),
		CheckPages: [][]contractsforge.Check{{
			{Name: "unit", Status: contractsforge.CheckCompleted, Conclusion: contractsforge.ConclusionSuccess},
			{Name: "lint", Status: contractsforge.CheckCompleted, Conclusion: contractsforge.ConclusionFailure},
		}},
	}
	reg := prRegistry(t, st, remote)

	out, err := runPR(t, reg, "checks", "--name", "alpha")
	if err != nil {
		t.Fatalf("checks: %v", err)
	}
	for _, want := range []string{"réussi unit", "échec lint"} {
		if !strings.Contains(out, want) {
			t.Fatalf("checks in French %q does not contain %q", out, want)
		}
	}
}

func TestPRForgeNotConnectedInFrenchNamesTheRemedy(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "fr")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	reg := prRegistry(t, st, &forgefake.Fake{Pull: forgefake.OpenPull(t), PullErr: contractsforge.ErrNotConnected})

	_, err := runPR(t, reg, "status", "--name", "alpha")
	if !errors.Is(err, contractsforge.ErrNotConnected) {
		t.Fatalf("status = %v, want the forge error kept in the chain", err)
	}
	if !strings.Contains(err.Error(), "herrscher connect ") || !strings.Contains(err.Error(), "aucun identifiant") {
		t.Fatalf("error %q is not the French remedy", err)
	}
}
