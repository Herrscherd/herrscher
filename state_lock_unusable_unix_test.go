//go:build unix

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/plugins/terminal/tui"
)

var errNoDaemonToAttach = errors.New("no daemon to attach")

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

func recordingAttach(attempts *int) daemonAttach {
	return daemonAttach{
		interactive: true,
		runner: attachRunner{
			log: silentLogger(),
			connect: func(context.Context, host.RuntimeLayout, string, string, i18n.Language) (*attachedDaemon, error) {
				*attempts++
				return nil, errNoDaemonToAttach
			},
			run: func(context.Context, context.CancelFunc, *clitext.Messages, tui.Backend, ...tui.Option) error {
				return nil
			},
		},
	}
}

func TestServeOnATerminalReportsAnUnusableStateLockInsteadOfAttachingToADaemon(t *testing.T) {
	statePath := unusableStateLock(t)
	attempts := 0
	_, attached, err := lockOrAttach(t.Context(), testRuntime(t), testMessages(), host.NewMessages(), i18n.English, statePath, "", nil, recordingAttach(&attempts))
	if attempts != 0 || attached {
		t.Fatalf("serve over an unusable state lock tried %d attaches (attached %v), want none", attempts, attached)
	}
	if err == nil || !strings.Contains(err.Error(), host.StateLockPath(statePath)) {
		t.Fatalf("serve over an unusable state lock = %v, want the lock error naming %s", err, host.StateLockPath(statePath))
	}
}

func TestServeOnATerminalAttachesWhenAnotherProcessHoldsTheStateLock(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	unlock, err := host.LockState(host.NewMessages(), statePath)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	attempts := 0
	_, _, err = lockOrAttach(t.Context(), testRuntime(t), testMessages(), host.NewMessages(), i18n.English, statePath, "", nil, recordingAttach(&attempts))
	if attempts != 1 || err == nil {
		t.Fatalf("serve while the state lock is held tried %d attaches (%v), want one attach and the held lock reported after it failed", attempts, err)
	}
}

func TestThePromptRegistryReportsAnUnusableStateLockInsteadOfActingAsAClient(t *testing.T) {
	statePath := unusableStateLock(t)
	_, err := newPromptRegistry(t.Context(), testRuntime(t), testMessages(), host.NewMessages(), config.Config{Instance: "work"}, i18n.English)
	if err == nil || !strings.Contains(err.Error(), host.StateLockPath(statePath)) {
		t.Fatalf("prompt registry over an unusable state lock = %v, want the lock error naming %s", err, host.StateLockPath(statePath))
	}
}
