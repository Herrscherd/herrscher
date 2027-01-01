package sessioncmd

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/shell"
)

func shellSaying(t *testing.T, lang i18n.Language, commandLine string) string {
	t.Helper()
	folder := shell.New(shell.Needs{
		Find:    func(string) (shell.Place, bool) { return shell.Place{Dir: t.TempDir()}, true },
		Approve: func(context.Context, string, string) (bool, string) { return true, "" },
	})
	shown, err := run(t, func(messages *clitext.Messages, name func(string) command.Name) command.LeafNode {
		return Shell(name, ShellNeeds{Messages: messages, Language: speaking(lang), Shell: folder, ApprovalWait: time.Second})
	}, lang, "shell", "demo", "--cmd", commandLine)
	if err != nil {
		t.Fatalf("session shell %q: %v", commandLine, err)
	}
	return shown
}

func TestSessionShellShowsWhatTheCommandWrote(t *testing.T) {
	if shown := shellSaying(t, i18n.English, "echo bonjour"); shown != "bonjour\n" {
		t.Fatalf("shown %q, want the output alone", shown)
	}
}

func TestSessionShellTellsTheExitCodeInTheLanguageOfTheOperator(t *testing.T) {
	want := map[i18n.Language]string{i18n.English: "[exit code 3]", i18n.French: "[code de sortie 3]"}
	for lang, line := range want {
		if shown := shellSaying(t, lang, "echo oops; exit 3"); !strings.Contains(shown, "oops") || !strings.HasSuffix(strings.TrimSpace(shown), line) {
			t.Fatalf("shown %q, want the text then %q", shown, line)
		}
	}
}

func TestSessionShellTellsThatItCutTheOutput(t *testing.T) {
	if shown := shellSaying(t, i18n.French, "head -c 20000 /dev/zero | tr '\\0' x"); !strings.Contains(shown, "[sortie tronquée]") {
		t.Fatalf("the end of the shown text is %q, want the cut told", shown[len(shown)-40:])
	}
}
