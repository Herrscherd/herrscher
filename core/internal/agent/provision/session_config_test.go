package provision_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/provision"
)

const (
	configuredSession = "main"
	configuredServer  = "agenda"
)

func sessionConfigsIn(dir string) provision.SessionConfigs {
	return provision.SessionConfigs{Dir: dir, Source: func(context.Context, provision.Scope) agent.MCPSource {
		return func() ([]agent.MCPServer, error) {
			return []agent.MCPServer{{Name: configuredServer, Type: "http", URL: "https://agenda.example/mcp", OAuth: true}}, nil
		}
	}}
}

func configPath(dir string) string {
	return filepath.Join(dir, configuredSession, "mcp.json")
}

func writeConfig(ctx context.Context, t *testing.T, dir string) provision.SessionConfig {
	t.Helper()
	config, err := sessionConfigsIn(dir).Write(ctx, backendfixture.Kind, provision.Scope{Session: configuredSession})
	if err != nil {
		t.Fatalf("Write: %v", err)
	}
	return config
}

func TestSessionNameMustBeASingleSegment(t *testing.T) {
	for _, name := range []string{"a/b", "../x", "..", ".", ""} {
		config, err := sessionConfigsIn(t.TempDir()).Write(t.Context(), backendfixture.Kind, provision.Scope{Session: name})
		if !errors.Is(err, provision.ErrSessionName) {
			t.Fatalf("session %q: err = %v, want ErrSessionName", name, err)
		}
		if config != (provision.SessionConfig{}) {
			t.Fatalf("session %q got config %+v, want none", name, config)
		}
	}
}

func TestLeftoverTempFileIsRemovedAtTheNextProvisioning(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, configuredSession), 0o700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	leftover := filepath.Join(dir, configuredSession, ".mcp.json.123")
	if err := os.WriteFile(leftover, []byte("partial"), 0o600); err != nil {
		t.Fatalf("leftover: %v", err)
	}
	writeConfig(t.Context(), t, dir)
	if _, err := os.Stat(leftover); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temporary file of a crash survived the next provisioning: %v", err)
	}
	if _, err := os.Stat(configPath(dir)); err != nil {
		t.Fatalf("config file: %v", err)
	}
}

func TestSessionMCPConfigGoesUnderTheVariableTheBackendDeclares(t *testing.T) {
	dir := t.TempDir()
	env := writeConfig(t.Context(), t, dir).Into(map[string]string{"A": "1"})
	if env[backendfixture.SessionMCPEnv] != configPath(dir) {
		t.Fatalf("env = %v, want the session file under %s", env, backendfixture.SessionMCPEnv)
	}
	if env["A"] != "1" {
		t.Fatalf("env = %v, want the other variables kept", env)
	}
}

func TestNoSessionMCPConfigLeavesTheEnvironmentAlone(t *testing.T) {
	env := provision.SessionConfig{}.Into(map[string]string{"A": "1"})
	if len(env) != 1 || env["A"] != "1" {
		t.Fatalf("env = %v, want only the variables it was given", env)
	}
}

func TestSessionMCPConfigIsWrittenOnlyForABackendThatDeclaresIt(t *testing.T) {
	const silent = "testbackend-no-session-mcp"
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	backendfixture.DeclareWithoutSessionMCP(&contracts.Default, silent)
	dir := t.TempDir()

	config, err := sessionConfigsIn(dir).Write(t.Context(), silent, provision.Scope{Session: configuredSession})
	if err != nil {
		t.Fatalf("Write for %s: %v", silent, err)
	}
	if config != (provision.SessionConfig{}) {
		t.Fatalf("config = %+v for a backend that reads none, want none", config)
	}
	if _, statErr := os.Stat(filepath.Join(dir, configuredSession)); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("session MCP folder written for a backend that reads none: %v", statErr)
	}

	writeConfig(t.Context(), t, dir)
	body, err := os.ReadFile(configPath(dir))
	if err != nil {
		t.Fatalf("session MCP config of a backend that declares it: %v", err)
	}
	if !strings.Contains(string(body), configuredServer) {
		t.Fatalf("config = %s, want it to name %s", body, configuredServer)
	}
}

func TestSessionMCPConfigFileIsPrivateAndRemovedWhenTheSessionEnds(t *testing.T) {
	dir := t.TempDir()
	ctx, endSession := context.WithCancel(t.Context())
	writeConfig(ctx, t, dir)
	info, err := os.Stat(configPath(dir))
	if err != nil {
		t.Fatalf("config file: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("config mode = %v, want 0600", info.Mode().Perm())
	}
	endSession()
	requireRemovedSoon(t, configPath(dir))
}

func requireRemovedSoon(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("config file %s still there after the session ended", path)
}
