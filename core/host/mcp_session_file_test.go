package host

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestSessionNameMustBeASingleSegment(t *testing.T) {
	useVaultState(t)
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	for _, name := range []string{"a/b", "../x", "..", ".", ""} {
		path, err := sessionMCPConfigFile(t.Context(), store, nil, state.Session{Name: name, Vendor: contracts.VendorClaude})
		if !errors.Is(err, errMCPSessionName) {
			t.Fatalf("session %q: err = %v, want errMCPSessionName", name, err)
		}
		if path != "" {
			t.Fatalf("session %q got config %q, want none", name, path)
		}
	}
}

func TestLeftoverTempFileIsRemovedAtTheNextProvisioning(t *testing.T) {
	provider, _ := oauthProviderServing(t, "AT-owner")
	fx := newHeaderFixture(t, provider, freshTokens())
	sess, _ := fx.store.FindSession(headerOwnerSession)
	dir := filepath.Join(filepath.Dir(DefaultStatePath()), mcpSessionsDir, sess.Name)
	if err := os.MkdirAll(dir, mcpSessionDirOK); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	leftover := filepath.Join(dir, ".mcp-crashed")
	if err := os.WriteFile(leftover, []byte("partial"), mcpSessionMode); err != nil {
		t.Fatalf("leftover: %v", err)
	}
	path, err := sessionMCPConfigFile(t.Context(), fx.store, fx.keeper, sess)
	if err != nil {
		t.Fatalf("sessionMCPConfigFile: %v", err)
	}
	if _, err := os.Stat(leftover); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temporary file of a crash survived the next provisioning: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("config file: %v", err)
	}
}

func TestSessionConfigWriteDoesNotFollowASymlinkAtItsPath(t *testing.T) {
	dir := t.TempDir()
	victim := filepath.Join(t.TempDir(), "victim")
	if err := os.WriteFile(victim, []byte("keep"), 0o600); err != nil {
		t.Fatalf("victim: %v", err)
	}
	if err := os.Symlink(victim, filepath.Join(dir, mcpSessionFile)); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	path, err := writeSessionConfig(dir, []byte("config"))
	if err != nil {
		t.Fatalf("writeSessionConfig: %v", err)
	}
	kept, err := os.ReadFile(victim)
	if err != nil || string(kept) != "keep" {
		t.Fatalf("the symlink target was written: %q, %v", kept, err)
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		t.Fatalf("config path is not a regular file: %v, %v", info, err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("config mode = %v, want 0600", info.Mode().Perm())
	}
	body, err := os.ReadFile(path)
	if err != nil || string(body) != "config" {
		t.Fatalf("config body = %q, %v", body, err)
	}
}

func TestWithMCPConfigPathHandsTheSessionFileToTheBackend(t *testing.T) {
	env := withMCPConfigPath(map[string]string{"A": "1"}, "/state/mcp-sessions/s1/mcp.json")
	if env[contracts.EnvMCPConfig] != "/state/mcp-sessions/s1/mcp.json" {
		t.Fatalf("env = %v, want the session file under %s", env, contracts.EnvMCPConfig)
	}
	if env["A"] != "1" {
		t.Fatalf("env = %v, want the other variables kept", env)
	}
}

func TestWithMCPConfigPathLeavesTheEnvironmentAloneWithoutAFile(t *testing.T) {
	base := map[string]string{"A": "1"}
	env := withMCPConfigPath(base, "")
	if _, set := env[contracts.EnvMCPConfig]; set {
		t.Fatalf("env = %v, want no MCP config variable without a file", env)
	}
}
