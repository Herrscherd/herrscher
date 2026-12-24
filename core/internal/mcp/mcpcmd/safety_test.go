package mcpcmd_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/vault"

	"github.com/Herrscherd/herrscher/core/gitenv"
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
	desk := newDesk(t, setup{probe: answering("", true)})
	store := desk.store
	_, err := desk.run(t, "import", args{"from": path})
	if err == nil || !strings.Contains(err.Error(), "--trust-tracked") {
		t.Fatalf("import of a tracked file without the flag = %v, want a refusal naming --trust-tracked", err)
	}
	if _, ok := store.FindMCPServer("docs"); ok {
		t.Fatal("a tracked file was imported without the flag")
	}
	if _, err := desk.run(t, "import", args{"from": path, "trust-tracked": "true"}); err != nil {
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
	desk := newDesk(t, setup{probe: answering("", true)})
	store := desk.store
	if _, err := desk.run(t, "import", args{"from": path}); err != nil {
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
	desk := newDesk(t, setup{probe: answering("", true)})
	store := desk.store
	_, err := desk.run(t, "import", args{"from": link})
	if err == nil || !strings.Contains(err.Error(), "symbolic link") {
		t.Fatalf("import through a symbolic link = %v, want a refusal", err)
	}
	if len(store.SnapshotMCPServers()) != 0 {
		t.Fatal("a symbolic link was imported")
	}
}

func TestMCPAddAndImportRefuseALineBreakInAValue(t *testing.T) {
	for _, value := range []string{`"abc\ndef1"`, `"abc\rdef1"`} {
		desk := newDesk(t, setup{probe: answering("", true)})
		store := desk.store
		_, err := desk.run(t, "add", args{"name": "docs", "command": "docs-bin", "env": `{"TOKEN":` + value + `}`})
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
	desk := newDesk(t, setup{probe: answering("", true)})
	store := desk.store
	if _, err := desk.run(t, "import", args{"from": path}); err == nil {
		t.Fatal("import of a value with a line break was accepted")
	}
	if len(store.SnapshotMCPServers()) != 0 {
		t.Fatal("import of a value with a line break registered servers")
	}
}

func TestMCPAddLeavesTheVaultAloneWhenTheNameIsTaken(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", true)})
	desk.addDocsWith(t, "first-secret-1")
	if _, err := desk.run(t, "add", args{"name": "docs", "command": "docs-bin", "env": `{"TOKEN":"second-secret-2"}`}); err == nil {
		t.Fatal("a second add under a taken name was accepted")
	}
	if got := desk.secretOf(t, "docs", "TOKEN"); got != "first-secret-1" {
		t.Fatalf("the refused add overwrote the vault entry: %q", got)
	}
}

func TestMCPAddForgetsItsVaultEntriesWhenTheRegistryFails(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", true)})
	path := desk.statePath
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := desk.run(t, "add", args{"name": "docs", "command": "docs-bin", "env": `{"TOKEN":"orphan-secret-3"}`}); err == nil {
		t.Fatal("an add the registry could not save was accepted")
	}
	if desk.secretOf(t, "docs", "TOKEN") != "" {
		t.Fatal("the vault kept the entry of an add the registry refused")
	}
}

func TestMCPRestartFailsClosedWhenTheVaultEntryIsGone(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", true)})
	store := desk.store
	desk.addDocsWith(t, "vault-secret-4")
	if err := vault.Edit(t.Context(), desk.vaultDir, false, func(opened *vault.Editor) error {
		return opened.Remove("mcp.docs.TOKEN")
	}); err != nil {
		t.Fatal(err)
	}
	_, err := desk.run(t, "restart", args{"name": "docs"})
	if err == nil || !strings.Contains(err.Error(), "TOKEN") || !strings.Contains(err.Error(), "mcp remove docs") {
		t.Fatalf("restart with a vault entry gone = %v, want a refusal naming the server, the key and mcp remove", err)
	}
	if _, ok := store.FindMCPServer("docs"); !ok {
		t.Fatal("the server was dropped from the registry")
	}
}

func TestMCPJournalNeverKeepsAFragmentOfASecretAcrossTheCut(t *testing.T) {
	stderr := "start " + journalSecret + strings.Repeat("y", 1000)
	desk := newDesk(t, setup{probe: answering(stderr, false)})
	desk.addDocsWith(t, journalSecret)
	if _, err := desk.run(t, "restart", args{"name": "docs"}); err != nil {
		t.Fatal(err)
	}
	listing, err := desk.run(t, "list", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(listing, masked) {
		t.Fatalf("the journal lost its masked line:\n%s", listing)
	}
	for start := 0; start+4 <= len(journalSecret); start++ {
		if fragment := journalSecret[start : start+4]; strings.Contains(listing, fragment) {
			t.Fatalf("the listing keeps %q of the secret:\n%s", fragment, listing)
		}
	}
}
