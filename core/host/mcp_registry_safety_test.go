package host

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/mcpweight"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/vault"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

const (
	importedDocument = `{"mcpServers":{"docs":{"command":"docs-bin"}}}`
	journalSecret    = "Zq7Wk3pLm9Rt2Vx8Hn4Bc6Dy1Fg5Js0"
)

func trackedImportFile(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		if out, err := gitenv.Command(t.Context(), append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q")
	path := filepath.Join(dir, ".mcp.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	git("add", ".mcp.json")
	git("-c", "user.name=t", "-c", "user.email=t@example.test", "commit", "-q", "-m", "track")
	return path
}

func TestMCPImportRefusesATrackedFileUnlessTheFlagIsGiven(t *testing.T) {
	path := trackedImportFile(t, importedDocument)
	cmds, store := mcpTestRegistry(t, fakeProbe("", true))
	_, err := runMCP(t, cmds, verbMCPImport, map[string]string{paramMCPFrom: path})
	if err == nil || !strings.Contains(err.Error(), "--trust-tracked") {
		t.Fatalf("import of a tracked file without the flag = %v, want a refusal naming --trust-tracked", err)
	}
	if _, ok := store.FindMCPServer("docs"); ok {
		t.Fatal("a tracked file was imported without the flag")
	}
	if _, err := runMCP(t, cmds, verbMCPImport, map[string]string{paramMCPFrom: path, paramMCPTrust: "true"}); err != nil {
		t.Fatalf("import of a tracked file with the flag: %v", err)
	}
	if _, ok := store.FindMCPServer("docs"); !ok {
		t.Fatal("the flagged import registered nothing")
	}
}

func TestMCPImportAcceptsAnUntrackedFileWithoutTheFlag(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".mcp.json")
	if err := os.WriteFile(path, []byte(importedDocument), 0o600); err != nil {
		t.Fatal(err)
	}
	cmds, store := mcpTestRegistry(t, fakeProbe("", true))
	if _, err := runMCP(t, cmds, verbMCPImport, map[string]string{paramMCPFrom: path}); err != nil {
		t.Fatalf("import of an untracked file: %v", err)
	}
	if _, ok := store.FindMCPServer("docs"); !ok {
		t.Fatal("the untracked import registered nothing")
	}
}

func TestMCPImportRefusesASymbolicLink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symbolic links need a privilege on windows")
	}
	target := filepath.Join(t.TempDir(), "real.json")
	if err := os.WriteFile(target, []byte(importedDocument), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link.json")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	cmds, store := mcpTestRegistry(t, fakeProbe("", true))
	_, err := runMCP(t, cmds, verbMCPImport, map[string]string{paramMCPFrom: link})
	if err == nil || !strings.Contains(err.Error(), "symbolic link") {
		t.Fatalf("import through a symbolic link = %v, want a refusal", err)
	}
	if len(store.SnapshotMCPServers()) != 0 {
		t.Fatal("a symbolic link was imported")
	}
}

func TestMCPAddAndImportRefuseALineBreakInAValue(t *testing.T) {
	for _, value := range []string{`"abc\ndef1"`, `"abc\rdef1"`} {
		cmds, store := mcpTestRegistry(t, fakeProbe("", true))
		_, err := runMCP(t, cmds, verbMCPAdd, map[string]string{paramName: "docs", paramMCPCmd: "docs-bin", paramMCPEnv: `{"TOKEN":` + value + `}`})
		if err == nil {
			t.Fatalf("add with the value %s was accepted", value)
		}
		if len(store.SnapshotMCPServers()) != 0 {
			t.Fatalf("add with the value %s registered the server", value)
		}
	}
	path := filepath.Join(t.TempDir(), "mcp.json")
	if err := os.WriteFile(path, []byte(`{"mcpServers":{"docs":{"command":"docs-bin","env":{"TOKEN":"abc\ndef1"}}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cmds, store := mcpTestRegistry(t, fakeProbe("", true))
	if _, err := runMCP(t, cmds, verbMCPImport, map[string]string{paramMCPFrom: path}); err == nil {
		t.Fatal("import of a value with a line break was accepted")
	}
	if len(store.SnapshotMCPServers()) != 0 {
		t.Fatal("import of a value with a line break registered servers")
	}
}

func TestMCPAddLeavesTheVaultAloneWhenTheNameIsTaken(t *testing.T) {
	cmds, store := mcpTestRegistry(t, fakeProbe("", true))
	addDocs(t, cmds, "first-secret-1")
	if _, err := runMCP(t, cmds, verbMCPAdd, map[string]string{paramName: "docs", paramMCPCmd: "docs-bin", paramMCPEnv: `{"TOKEN":"second-secret-2"}`}); err == nil {
		t.Fatal("a second add under a taken name was accepted")
	}
	if got := docsEnv(t, store)["TOKEN"]; got != "first-secret-1" {
		t.Fatalf("the refused add overwrote the vault entry: %q", got)
	}
}

func TestMCPAddForgetsItsVaultEntriesWhenTheRegistryFails(t *testing.T) {
	cmds, _, path := mcpTestRegistryAt(t, fakeProbe("", true))
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := runMCP(t, cmds, verbMCPAdd, map[string]string{paramName: "docs", paramMCPCmd: "docs-bin", paramMCPEnv: `{"TOKEN":"orphan-secret-3"}`}); err == nil {
		t.Fatal("an add the registry could not save was accepted")
	}
	if vaultHas(t, "mcp.docs.TOKEN") {
		t.Fatal("the vault kept the entry of an add the registry refused")
	}
}

func TestMCPRestartFailsClosedWhenTheVaultEntryIsGone(t *testing.T) {
	cmds, store := mcpTestRegistry(t, fakeProbe("", true))
	addDocs(t, cmds, "vault-secret-4")
	if err := vault.Edit(t.Context(), vault.DefaultDir(), false, func(opened *vault.Editor) error {
		return opened.Remove("mcp.docs.TOKEN")
	}); err != nil {
		t.Fatal(err)
	}
	_, err := runMCP(t, cmds, verbMCPRestart, map[string]string{paramName: "docs"})
	if err == nil || !strings.Contains(err.Error(), "TOKEN") || !strings.Contains(err.Error(), "mcp remove docs") {
		t.Fatalf("restart with a vault entry gone = %v, want a refusal naming the server, the key and mcp remove", err)
	}
	if _, ok := store.FindMCPServer("docs"); !ok {
		t.Fatal("the server was dropped from the registry")
	}
}

func TestMCPJournalNeverKeepsAFragmentOfASecretAcrossTheCut(t *testing.T) {
	stderr := "start " + journalSecret + strings.Repeat("y", 1000)
	cmds, _ := mcpTestRegistry(t, fakeProbe(stderr, false))
	addDocs(t, cmds, journalSecret)
	if _, err := runMCP(t, cmds, verbMCPRestart, map[string]string{paramName: "docs"}); err != nil {
		t.Fatal(err)
	}
	listing, err := runMCP(t, cmds, verbMCPList, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(listing, mcpRedacted) {
		t.Fatalf("the journal lost its masked line:\n%s", listing)
	}
	for start := 0; start+4 <= len(journalSecret); start++ {
		if fragment := journalSecret[start : start+4]; strings.Contains(listing, fragment) {
			t.Fatalf("the listing keeps %q of the secret:\n%s", fragment, listing)
		}
	}
}

func TestMCPWeighedMasksEachServerStderr(t *testing.T) {
	servers := []agent.MCPServer{{Name: "docs", Command: "docs-bin", Env: map[string]string{"TOKEN": journalSecret}}}
	results := mcpWeighed([]mcpweight.Result{{Name: "docs", Stderr: "boom " + journalSecret}}, servers)
	if strings.Contains(results[0].Stderr, journalSecret) || !strings.Contains(results[0].Stderr, mcpRedacted) {
		t.Fatalf("the weight of a server shows its secret: %q", results[0].Stderr)
	}
}

func TestRemoteMaterializeRefusesAProviderFileTheRepositoryTracks(t *testing.T) {
	dst := t.TempDir()
	const committed = `{"mcpServers":{"committed":{"command":"x"}}}`
	git := func(args ...string) {
		t.Helper()
		if out, err := gitenv.Command(t.Context(), append([]string{"-C", dst}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	declareWorkspaceBackend(t)
	git("init", "-q")
	if err := os.WriteFile(filepath.Join(dst, backendfixture.WorkspaceFile), []byte(committed), 0o600); err != nil {
		t.Fatal(err)
	}
	git("add", backendfixture.WorkspaceFile)
	git("-c", "user.name=t", "-c", "user.email=t@example.test", "commit", "-q", "-m", "track")
	err := materializeStaged(t, dst)
	if tracked, ok := errors.AsType[*agent.TrackedFileError](err); !ok || tracked.Path != backendfixture.WorkspaceFile {
		t.Fatalf("remote materialize over a tracked file = %v, want TrackedFileError for .mcp.json", err)
	}
	if got := readHostFile(t, filepath.Join(dst, backendfixture.WorkspaceFile)); got != committed {
		t.Fatalf("the tracked file was rewritten: %s", got)
	}
}

func TestRemoteMaterializeRefusesAFileWithoutAFootprint(t *testing.T) {
	declareWorkspaceBackend(t)
	dst := t.TempDir()
	const hand = `{"mcpServers":{"mine":{"command":"x"}}}`
	if err := os.WriteFile(filepath.Join(dst, backendfixture.WorkspaceFile), []byte(hand), 0o600); err != nil {
		t.Fatal(err)
	}
	err := materializeStaged(t, dst)
	if foreign, ok := errors.AsType[*agent.ForeignFileError](err); !ok || foreign.Path != backendfixture.WorkspaceFile {
		t.Fatalf("remote materialize over a file Herrscher never wrote = %v, want ForeignFileError for .mcp.json", err)
	}
	if got := readHostFile(t, filepath.Join(dst, backendfixture.WorkspaceFile)); got != hand {
		t.Fatalf("the file Herrscher never wrote was overwritten: %s", got)
	}
}

func addDocs(t *testing.T, cmds map[string]mountedCommand, secret string) {
	t.Helper()
	if _, err := runMCP(t, cmds, verbMCPAdd, map[string]string{paramName: "docs", paramMCPCmd: "docs-bin", paramMCPEnv: `{"TOKEN":"` + secret + `"}`}); err != nil {
		t.Fatalf("add docs: %v", err)
	}
}

func vaultHas(t *testing.T, name string) bool {
	t.Helper()
	found := true
	if err := vault.Edit(t.Context(), vault.DefaultDir(), false, func(opened *vault.Editor) error {
		_, err := opened.Value(name)
		found = !errors.Is(err, vault.ErrNotFound)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return found
}

func materializeStaged(t *testing.T, dst string) error {
	t.Helper()
	declareWorkspaceBackend(t)
	a, err := agent.NewStore(t.TempDir()).Create(agent.CreateSpec{Name: "roblox", Soul: "at {{WORKTREE}}"})
	if err != nil {
		t.Fatal(err)
	}
	a.Backend = backendfixture.Kind
	a.MCPSource = noMCPRegistry()
	payload, err := stageAgentTar(t.Context(), clitext.NewMessages(), agent.Workspaces{}, a, dst, "/far/bin/herrscher")
	if err != nil {
		t.Fatal(err)
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		_, copyErr := io.Copy(w, payload)
		obs.LogCleanup(copyErr)
		obs.LogCleanup(w.Close())
	}()
	old := os.Stdin
	os.Stdin = r
	defer func() {
		os.Stdin = old
		obs.LogCleanup(r.Close())
	}()
	return RunWorktree(t.Context(), clitext.NewMessages(), clitext.NewMessages(), []string{"materialize", "--worktree", dst})
}

func readHostFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestMCPJournalMasksASecretStraddlingTheStderrWindow(t *testing.T) {
	const lastLinePrefix = "\nlast "
	window := strings.Repeat("y", mcpweight.StderrTailBytes-len(lastLinePrefix)-len(journalSecret)) + lastLinePrefix + journalSecret
	if len(window) != mcpweight.StderrTailBytes {
		t.Fatalf("the window holds %d bytes, want the %d of the cut", len(window), mcpweight.StderrTailBytes)
	}
	var stored state.MCPServer
	recordProbe(&stored, mcpweight.Result{Stderr: window}, map[string]string{"TOKEN": journalSecret})
	if want := "last " + mcpRedacted; stored.Journal != want {
		t.Fatalf("the journal = %q, want %q", stored.Journal, want)
	}
	for start := 0; start+4 <= len(journalSecret); start++ {
		if fragment := journalSecret[start : start+4]; strings.Contains(stored.Journal, fragment) {
			t.Fatalf("the journal keeps %q of the secret", fragment)
		}
	}
}
