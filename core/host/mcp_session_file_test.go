package host

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestSessionNameMustBeASingleSegment(t *testing.T) {
	useVaultState(t)
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	for _, name := range []string{"a/b", "../x", "..", ".", ""} {
		config, err := sessionMCPConfigFile(t.Context(), store, nil, state.Session{Person: authz.LocalPersonID, Name: name, Vendor: backendfixture.Kind}, backendfixture.Kind)
		if !errors.Is(err, errMCPSessionName) {
			t.Fatalf("session %q: err = %v, want errMCPSessionName", name, err)
		}
		if config.path != "" {
			t.Fatalf("session %q got config %q, want none", name, config.path)
		}
	}
}

func TestLeftoverTempFileIsRemovedAtTheNextProvisioning(t *testing.T) {
	fx := newHeaderFixture(t, oauthProviderServing(t, "AT-owner"))
	sess, _ := fx.store.FindSession(headerOwnerSession)
	dir := filepath.Join(filepath.Dir(DefaultStatePath()), mcpSessionsDir, sess.Name)
	if err := os.MkdirAll(dir, mcpSessionDirOK); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	leftover := filepath.Join(dir, ".mcp.json.123")
	if err := os.WriteFile(leftover, []byte("partial"), mcpSessionMode); err != nil {
		t.Fatalf("leftover: %v", err)
	}
	config, err := sessionMCPConfigFile(t.Context(), fx.store, fx.keeper, sess, sess.Vendor)
	if err != nil {
		t.Fatalf("sessionMCPConfigFile: %v", err)
	}
	if _, err := os.Stat(leftover); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temporary file of a crash survived the next provisioning: %v", err)
	}
	if _, err := os.Stat(config.path); err != nil {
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

func TestSessionMCPConfigGoesUnderTheVariableTheBackendDeclares(t *testing.T) {
	config := sessionMCPConfig{variable: backendfixture.SessionMCPEnv, path: "/state/mcp-sessions/s1/mcp.json"}
	env := config.into(map[string]string{"A": "1"})
	if env[backendfixture.SessionMCPEnv] != "/state/mcp-sessions/s1/mcp.json" {
		t.Fatalf("env = %v, want the session file under %s", env, backendfixture.SessionMCPEnv)
	}
	if env["A"] != "1" {
		t.Fatalf("env = %v, want the other variables kept", env)
	}
}

func TestNoSessionMCPConfigLeavesTheEnvironmentAlone(t *testing.T) {
	env := sessionMCPConfig{}.into(map[string]string{"A": "1"})
	if len(env) != 1 || env["A"] != "1" {
		t.Fatalf("env = %v, want only the variables it was given", env)
	}
}

func TestSessionMCPConfigIsWrittenOnlyForABackendThatDeclaresIt(t *testing.T) {
	const silent = "testbackend-no-session-mcp"
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	backendfixture.DeclareWithoutSessionMCP(&contracts.Default, silent)
	fx := newHeaderFixture(t, oauthProviderServing(t, "AT-owner"))
	sess, _ := fx.store.FindSession(headerOwnerSession)
	sessionDir := filepath.Join(filepath.Dir(DefaultStatePath()), mcpSessionsDir, sess.Name)

	sess.Vendor = silent
	config, err := sessionMCPConfigFile(t.Context(), fx.store, fx.keeper, sess, sess.Vendor)
	if err != nil {
		t.Fatalf("sessionMCPConfigFile for %s: %v", silent, err)
	}
	if config != (sessionMCPConfig{}) {
		t.Fatalf("config = %+v for a backend that reads none, want none", config)
	}
	if _, statErr := os.Stat(sessionDir); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("session MCP folder written for a backend that reads none: %v", statErr)
	}

	sess.Vendor = backendfixture.Kind
	config, err = sessionMCPConfigFile(t.Context(), fx.store, fx.keeper, sess, sess.Vendor)
	if err != nil {
		t.Fatalf("sessionMCPConfigFile for %s: %v", backendfixture.Kind, err)
	}
	if config.variable != backendfixture.SessionMCPEnv {
		t.Fatalf("variable = %q, want the declared %s", config.variable, backendfixture.SessionMCPEnv)
	}
	if config.path != filepath.Join(sessionDir, mcpSessionFile) {
		t.Fatalf("path = %q, want %s", config.path, filepath.Join(sessionDir, mcpSessionFile))
	}
	if _, err := os.Stat(config.path); err != nil {
		t.Fatalf("session MCP config of a backend that declares it: %v", err)
	}
}

func TestSeedKindOfASessionWithoutVendorIsTheBackendItsCommandLaunches(t *testing.T) {
	t.Setenv("HERRSCHER_BACKEND", "")
	session := state.Session{Person: authz.LocalPersonID, Name: "s1", Cmd: backendfixture.Kind + " -p"}
	kind, err := installedBackends(nil).KindIfAny(t.Context(), wishOf(&session))
	if err != nil {
		t.Fatalf("KindIfAny: %v", err)
	}
	if kind != backendfixture.Kind {
		t.Fatalf("kind = %q, want %s, the backend its command launches", kind, backendfixture.Kind)
	}
}

func TestSessionMCPConfigFileIsPrivateAndRemovedWhenTheSessionEnds(t *testing.T) {
	fx := newHeaderFixture(t, oauthProviderServing(t, "AT-owner"))
	sess, _ := fx.store.FindSession(headerOwnerSession)
	ctx, endSession := context.WithCancel(t.Context())
	config, err := sessionMCPConfigFile(ctx, fx.store, fx.keeper, sess, sess.Vendor)
	if err != nil {
		t.Fatalf("sessionMCPConfigFile: %v", err)
	}
	path := config.path
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("config file: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("config mode = %v, want 0600", info.Mode().Perm())
	}
	endSession()
	if !holdsWithin(t, pollEvery(t, 10*time.Millisecond), 2*time.Second, func() bool {
		_, err := os.Stat(path)
		return errors.Is(err, os.ErrNotExist)
	}) {
		t.Fatalf("config file %s still there after the session ended", path)
	}
}
