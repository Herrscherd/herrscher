package manager

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/vault"
	"github.com/Herrscherd/herrscher/internal/testsupport/vaultstate"
)

func TestMain(m *testing.M) {
	if err := os.Setenv("HERRSCHER_BACKEND", "claude"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	backendfixture.DeclareVendors(&contracts.Default)
	code, err := runSandboxed(m)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		code = 1
	}
	os.Exit(code)
}

func runSandboxed(m *testing.M) (int, error) {
	root, err := os.MkdirTemp("", "manager-sandbox-")
	if err != nil {
		return 1, err
	}
	code, runErr := runWithHome(m, root)
	return code, errors.Join(runErr, os.RemoveAll(root))
}

func runWithHome(m *testing.M, root string) (int, error) {
	home := filepath.Join(root, "home")
	if err := os.Mkdir(home, 0o700); err != nil {
		return 1, err
	}
	for key, value := range sandboxEnvironment(home) {
		if err := os.Setenv(key, value); err != nil {
			return 1, err
		}
	}
	cleanup, err := vaultstate.Isolate()
	if err != nil {
		return 1, err
	}
	code := m.Run()
	return code, cleanup()
}

func sandboxEnvironment(home string) map[string]string {
	return map[string]string{
		"HOME":            home,
		"XDG_CONFIG_HOME": filepath.Join(home, ".config"),
		"XDG_STATE_HOME":  filepath.Join(home, ".local", "state"),
		"XDG_DATA_HOME":   filepath.Join(home, ".local", "share"),
		"XDG_CACHE_HOME":  filepath.Join(home, ".cache"),
	}
}

func TestTheSuiteNeverReachesTheRealHome(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	assertInSandbox(t, "HOME", home)
	for key := range sandboxEnvironment(home) {
		if key != "HOME" {
			assertInSandbox(t, key, os.Getenv(key))
		}
	}
	assertInSandbox(t, "the daemon state", vault.DefaultDir())
	if got := os.Getenv(vaultstate.KeyringVar); got != vaultstate.KeyringMocked {
		t.Fatalf("%s = %q, want the system keyring mocked", vaultstate.KeyringVar, got)
	}
}

func assertInSandbox(t *testing.T, what, path string) {
	t.Helper()
	rel, err := filepath.Rel(os.TempDir(), path)
	if path == "" || err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		t.Fatalf("%s = %q, want a path inside the sandbox under %s", what, path, os.TempDir())
	}
}
