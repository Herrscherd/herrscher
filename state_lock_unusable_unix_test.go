//go:build unix

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/host"
)

func unusableStateLock(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", dir)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("HERRSCHER_LANG", "en")
	t.Setenv("HERRSCHER_INSTANCE_ID", "")
	t.Setenv("HERRSCHER_OWNER_ID", "")
	statePath := filepath.Join(dir, "state.json")
	if err := os.Mkdir(host.StateLockPath(statePath), 0o700); err != nil {
		t.Fatal(err)
	}
	return statePath
}

func TestThePromptRegistryReportsAnUnusableStateLockInsteadOfActingAsAClient(t *testing.T) {
	statePath := unusableStateLock(t)
	_, err := newPromptRegistry(t.Context(), testRuntime(t), testMessages(), clitext.NewMessages(), config.Config{Instance: "work"}, i18n.English)
	if err == nil || !strings.Contains(err.Error(), host.StateLockPath(statePath)) {
		t.Fatalf("prompt registry over an unusable state lock = %v, want the lock error naming %s", err, host.StateLockPath(statePath))
	}
}
