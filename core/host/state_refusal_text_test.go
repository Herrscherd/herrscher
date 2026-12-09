package host

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestAStateRefusalReachesTheUserInEachLanguage(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	if err := os.WriteFile(path, []byte(`{"format": 2, "sessions": []}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HERRSCHER_STATE_DIR", dir)
	messages := newHostMessages()
	_, err := persistedSessions(messages)
	cliMessages := clitext.NewMessages()
	english := localizeHostError(messages, cliMessages, i18n.English, err).Error()
	french := localizeHostError(messages, cliMessages, i18n.French, err).Error()
	if !strings.Contains(english, path) || !strings.Contains(english, "delete that file") {
		t.Fatalf("English refusal = %q, want the state path and the cli.state.incompatible text", english)
	}
	if !strings.Contains(french, path) || !strings.Contains(french, "supprimez ce fichier") {
		t.Fatalf("French refusal = %q, want the state path and the cli.state.incompatible text", french)
	}
}
