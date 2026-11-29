package main

import (
	"os"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/host"
)

func TestAPromptWindowOnAnUnusableStateLockReportsTheLockInsteadOfDialingADaemon(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	if err := os.Mkdir(host.StateLockPath(host.DefaultStatePath()), 0o700); err != nil {
		t.Fatal(err)
	}
	err := runPromptWindow(t.Context(), testRuntime(t), clitext.NewMessages(), host.NewMessages(), "task", "hello")
	if err == nil || host.IsDaemonNotRunning(err) || strings.Contains(err.Error(), "herrscher-command-") {
		t.Fatalf("runPromptWindow on a directory lock = %v, want the lock error", err)
	}
	if !strings.Contains(err.Error(), host.StateLockPath(host.DefaultStatePath())) {
		t.Fatalf("runPromptWindow on a directory lock = %v, want the lock path named", err)
	}
}

func TestADaemonDownNoticeWithoutARecordedIDNamesNoSocket(t *testing.T) {
	layout := testRuntime(t)
	for name, socketText := range map[string]func(*clitext.Messages, i18n.Language, string) (string, error){"health": daemonDownText, "usage": usageDaemonDownText} {
		for _, lang := range []i18n.Language{i18n.English, i18n.French} {
			text, err := daemonDownNotice(clitext.NewMessages(), lang, layout, "", socketText)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(text, "herrscher-command-") || !strings.Contains(text, "herrscher serve") {
				t.Errorf("%s %s notice without an id = %q, want no socket path", name, lang, text)
			}
		}
	}
}
