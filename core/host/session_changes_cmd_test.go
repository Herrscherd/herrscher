package host

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func changesFixtureRepo(t *testing.T) string {
	t.Helper()
	ctx := t.Context()
	dir := filepath.Join(t.TempDir(), "work")
	gitIn(ctx, t, t.TempDir(), "init", "-q", "-b", "main", dir)
	sessionforgetest.Commit(t, dir, "v1\n")
	gitIn(ctx, t, dir, "checkout", "-q", "-b", "feat")
	sessionforgetest.Commit(t, dir, "v2\n")
	writeFrame(t, dir, "v3\n")
	return dir
}

func changesRegistry(t *testing.T, st *state.State) *cli.Registry {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	mountTestLeaf(t, reg, func(name func(string) contracts.Name) contracts.LeafNode {
		return sessionChangesVerb(name, clitext.NewMessages(), fixedLanguage(i18n.English), st)
	})
	return reg
}

func runChanges(t *testing.T, reg *cli.Registry, args ...string) (string, error) {
	t.Helper()
	argv := append([]string{nsSession, "changes"}, args...)
	res, err := reg.Dispatch(t.Context(), argv)
	if err != nil {
		return "", err
	}
	return renderResult(res, reg.WantsJSON(argv))
}

func sessionsSnapshot(t *testing.T, st *state.State) string {
	t.Helper()
	sess, ok := st.FindSession("alpha")
	if !ok {
		t.Fatal("session alpha missing")
	}
	b, err := json.Marshal(sess)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSessionChangesReportsCommittedAndUncommittedDiff(t *testing.T) {
	dir := changesFixtureRepo(t)
	st := sessionforgetest.State(t, dir, "")
	reg := changesRegistry(t, st)

	out, err := runChanges(t, reg, "--name=alpha", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var view struct {
		Session   string `json:"session"`
		Base      string `json:"base"`
		MergeBase string `json:"mergeBase"`
		Head      string `json:"head"`
		Files     []struct {
			Path   string `json:"path"`
			Status string `json:"status"`
			Added  int    `json:"added"`
		} `json:"files"`
		Totals struct {
			Files int `json:"files"`
			Added int `json:"added"`
		} `json:"totals"`
		Truncated bool `json:"truncated"`
	}
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if view.Session != "alpha" || view.Base != "main" || view.MergeBase == "" || view.Head == "" {
		t.Fatalf("view = %+v", view)
	}
	if len(view.Files) != 1 || view.Files[0].Path != "frame.go" || view.Files[0].Status != "modified" {
		t.Fatalf("files = %+v", view.Files)
	}
	if view.Totals.Files != 1 || view.Totals.Added < 1 || view.Truncated {
		t.Fatalf("totals = %+v truncated = %v", view.Totals, view.Truncated)
	}
}

func TestSessionChangesLeavesStateUntouched(t *testing.T) {
	dir := changesFixtureRepo(t)
	st := sessionforgetest.State(t, dir, "")
	reg := changesRegistry(t, st)
	before := sessionsSnapshot(t, st)

	if _, err := runChanges(t, reg, "--name=alpha", "--json"); err != nil {
		t.Fatal(err)
	}

	if after := sessionsSnapshot(t, st); after != before {
		t.Fatalf("session changed:\nbefore %s\nafter  %s", before, after)
	}
}

func TestSessionChangesRefusesUnknownSession(t *testing.T) {
	st := sessionforgetest.State(t, changesFixtureRepo(t), "")
	reg := changesRegistry(t, st)

	_, err := runChanges(t, reg, "--name=ghost", "--json")
	var notFound *NotFoundError
	if !errors.As(err, &notFound) {
		t.Fatalf("err = %v, want NotFoundError", err)
	}
}

func TestSessionChangesRefusesRemoteSession(t *testing.T) {
	dir := changesFixtureRepo(t)
	st := sessionforgetest.State(t, dir, "")
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "remote", ChannelID: "chan-remote", Dir: dir, Host: "vps"}, nil); err != nil {
		t.Fatal(err)
	}
	reg := changesRegistry(t, st)

	_, err := runChanges(t, reg, "--name=remote", "--json")
	if err == nil || !strings.Contains(err.Error(), "another machine") {
		t.Fatalf("err = %v, want refusal for a remote session", err)
	}
}

func TestSessionChangesRefusesSessionWithoutDirectory(t *testing.T) {
	st := sessionforgetest.State(t, changesFixtureRepo(t), "")
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "bare", ChannelID: "chan-bare"}, nil); err != nil {
		t.Fatal(err)
	}
	reg := changesRegistry(t, st)

	_, err := runChanges(t, reg, "--name=bare", "--json")
	if err == nil || !strings.Contains(err.Error(), "no directory") {
		t.Fatalf("err = %v, want refusal for a session without directory", err)
	}
}

func TestSessionChangesReportsGitFailureInItsOwnWords(t *testing.T) {
	plain := t.TempDir()
	st := sessionforgetest.State(t, changesFixtureRepo(t), "")
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "plain", ChannelID: "chan-plain", Dir: plain}, nil); err != nil {
		t.Fatal(err)
	}
	reg := changesRegistry(t, st)

	_, err := runChanges(t, reg, "--name=plain", "--json")
	if err == nil || !strings.Contains(err.Error(), "git could not read") {
		t.Fatalf("err = %v, want keyed git failure", err)
	}
}

func TestSessionChangesFingerprintIsTheHashRevertAccepts(t *testing.T) {
	dir := changesFixtureRepo(t)
	st := sessionforgetest.State(t, dir, "")

	out, err := runChanges(t, changesRegistry(t, st), "--name=alpha", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var view struct {
		Files []struct {
			Path        string `json:"path"`
			Fingerprint string `json:"fingerprint"`
		} `json:"files"`
	}
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if len(view.Files) != 1 || view.Files[0].Path != "frame.go" {
		t.Fatalf("files = %+v", view.Files)
	}
	fingerprint := view.Files[0].Fingerprint
	if want := gitOutput(t, dir, "hash-object", "--", "frame.go"); fingerprint != want {
		t.Fatalf("fingerprint = %q, want %q", fingerprint, want)
	}
	if _, err := runSessionRevert(t, st, "frame.go", fingerprint); err != nil {
		t.Fatalf("revert refused the reported fingerprint: %v", err)
	}
}

func TestSessionChangesGivesTheHeadSHAOnlyWhenTheWorktreeIsClean(t *testing.T) {
	dir := changesFixtureRepo(t)
	st := sessionforgetest.State(t, dir, "")
	reg := changesRegistry(t, st)

	dirtyOut, err := runChanges(t, reg, "--name=alpha", "--json")
	if err != nil {
		t.Fatal(err)
	}
	if headSHAIn(t, dirtyOut) != "" {
		t.Fatalf("headSha with an uncommitted change = %q, want none", headSHAIn(t, dirtyOut))
	}

	sessionforgetest.Commit(t, dir, "v4\n")
	cleanOut, err := runChanges(t, reg, "--name=alpha", "--json")
	if err != nil {
		t.Fatal(err)
	}
	head := strings.TrimSpace(gitOutputIn(t, dir, "rev-parse", "HEAD"))
	if got := headSHAIn(t, cleanOut); got != head {
		t.Fatalf("headSha = %q, want the HEAD the diff was read at %q", got, head)
	}
}

func headSHAIn(t *testing.T, out string) string {
	t.Helper()
	var view struct {
		HeadSHA string `json:"headSha"`
	}
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	return view.HeadSHA
}

func gitOutputIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := gitenv.Command(t.Context(), args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return string(out)
}
