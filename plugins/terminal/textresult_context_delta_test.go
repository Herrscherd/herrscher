package terminal

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/language"
)

func isolateTerminalConfig(t *testing.T, body string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("LANG", "en_US.UTF-8")
	t.Setenv(language.EnvVar, "")
	state := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", state)
	if err := os.WriteFile(filepath.Join(state, "config.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestTextResultStaysExactBesideAContextDeltaReadAsOff(t *testing.T) {
	for _, body := range []string{`{"contextDelta": {"enabled": true}}`, `{"contextDelta": {"enabled": "yes"}}`} {
		isolateTerminalConfig(t, body)
		requireExactTextResult(t)
	}
}

func TestTerminalFailureKeepsItsCauseAloneBesideAContextDeltaReadAsOff(t *testing.T) {
	isolateTerminalConfig(t, `{"contextDelta": {"enabled": "yes"}}`)
	cause := errors.New("boom")
	term := &Terminal{messages: clitext.NewMessages()}
	err := term.terminalFailure(cause, clitext.ErrorLine, clitext.Params{clitext.ParamMessage: "boom"})
	if !errors.Is(err, cause) || strings.Contains(err.Error(), "contextDelta") {
		t.Fatalf("err = %q, want the failure alone with its cause", err)
	}
}

func requireExactTextResult(t *testing.T) {
	t.Helper()
	notice := contracts.NoticeResult(contracts.Notice{Code: contracts.CodeSessionClosed, Args: []contracts.Arg{contracts.Text("Name", "demo")}})
	term := &Terminal{messages: clitext.NewMessages()}
	got, err := term.textResult(notice, nil)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := cli.Render(clitext.NewMessages(), notice, nil, i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	if got != plain {
		t.Fatalf("text = %q, want %q", got, plain)
	}
}
