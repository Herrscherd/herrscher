package host

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func filesRegistry(t *testing.T, st *state.State) *cli.Registry {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	mountTestLeaf(t, reg, func(name func(string) contracts.Name) contracts.LeafNode {
		return sessionFilesVerb(name, clitext.NewMessages(), fixedLanguage(i18n.English), st)
	})
	return reg
}

func runFiles(t *testing.T, reg *cli.Registry, args ...string) (string, error) {
	t.Helper()
	argv := append([]string{nsSession, "files"}, args...)
	res, err := reg.Dispatch(t.Context(), argv)
	if err != nil {
		return "", err
	}
	return renderResult(res, reg.WantsJSON(argv))
}

func filesOf(t *testing.T, out string) []string {
	t.Helper()
	var view struct {
		Files     []string `json:"files"`
		Truncated bool     `json:"truncated"`
	}
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	return view.Files
}

func TestSessionFilesListsTheWorktreeAsJSON(t *testing.T) {
	dir := changesFixtureRepo(t)
	writeFile(t, filepath.Join(dir, "notes.md"), "n\n")
	st := sessionforgetest.State(t, dir, "")

	out, err := runFiles(t, filesRegistry(t, st), "--name=alpha", "--json")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"frame.go", "notes.md"}; !slices.Equal(filesOf(t, out), want) {
		t.Fatalf("files = %q, want %q\n%s", filesOf(t, out), want, out)
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal([]byte(out), &keys); err != nil {
		t.Fatal(err)
	}
	if len(keys) != 2 || keys["files"] == nil || keys["truncated"] == nil {
		t.Fatalf("keys = %v, want exactly files and truncated", keys)
	}
}

func TestSessionFilesQueryAndLimitReachTheReader(t *testing.T) {
	dir := changesFixtureRepo(t)
	writeFile(t, filepath.Join(dir, "xframe.go"), "e\n")
	st := sessionforgetest.State(t, dir, "")
	reg := filesRegistry(t, st)

	out, err := runFiles(t, reg, "--name=alpha", "--query=XFRAME", "--limit=5", "--json")
	if err != nil {
		t.Fatal(err)
	}
	if got := filesOf(t, out); !slices.Equal(got, []string{"xframe.go"}) {
		t.Fatalf("files = %q, want only the query match", got)
	}
}

func TestSessionFilesTextPrintsOneEscapedPathPerLine(t *testing.T) {
	dir := changesFixtureRepo(t)
	writeFile(t, filepath.Join(dir, "tab\there.txt"), "t\n")
	st := sessionforgetest.State(t, dir, "")

	out, err := runFiles(t, filesRegistry(t, st), "--name=alpha")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `tab\there.txt`) || strings.ContainsRune(out, '\t') {
		t.Fatalf("text output = %q, want the tab escaped", out)
	}
	if lines := strings.Split(strings.TrimSpace(out), "\n"); len(lines) != 2 {
		t.Fatalf("lines = %q, want one per path", lines)
	}
}

func TestSessionFilesRefusesRemoteSession(t *testing.T) {
	dir := changesFixtureRepo(t)
	st := sessionforgetest.State(t, dir, "")
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "remote", ChannelID: "chan-remote", Dir: dir, Host: "vps"}, nil); err != nil {
		t.Fatal(err)
	}

	_, err := runFiles(t, filesRegistry(t, st), "--name=remote", "--json")
	if err == nil || !strings.Contains(err.Error(), "another machine") {
		t.Fatalf("err = %v, want refusal for a remote session", err)
	}
}

func TestSessionFilesLimitIsDefaultedAndCapped(t *testing.T) {
	if got := sessionFilesLimit(contracts.Input{Args: map[string]string{}}); got != sessionFilesDefaultLimit {
		t.Fatalf("default limit = %d, want %d", got, sessionFilesDefaultLimit)
	}
	if got := sessionFilesLimit(contracts.Input{Args: map[string]string{sessionFilesLimitParam: "5000"}}); got != sessionFilesMaxLimit {
		t.Fatalf("limit = %d, want the cap %d", got, sessionFilesMaxLimit)
	}
}
