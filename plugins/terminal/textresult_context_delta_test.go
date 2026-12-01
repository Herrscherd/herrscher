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
	"github.com/Herrscherd/herrscher/core/config"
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

func TestTextResultSurfacesAnInvalidContextDelta(t *testing.T) {
	isolateTerminalConfig(t, `{"contextDelta": {"enabled": "yes"}}`)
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
	if !strings.Contains(got, `contextDelta.enabled takes true or false, not "yes"`) || !strings.HasSuffix(got, "\n"+plain) {
		t.Fatalf("text = %q, want the contextDelta notice above %q", got, plain)
	}
	if strings.Contains(got, config.DefaultPath()) {
		t.Fatalf("text = %q, tool output must not name the config path", got)
	}
}

func TestTextResultStaysExactForAValidContextDelta(t *testing.T) {
	isolateTerminalConfig(t, `{"contextDelta": {"enabled": true}}`)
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

func TestTerminalFailureSurfacesAnInvalidContextDelta(t *testing.T) {
	isolateTerminalConfig(t, `{"contextDelta": {"enabled": "yes"}}`)
	cause := errors.New("boom")
	term := &Terminal{messages: clitext.NewMessages()}
	err := term.terminalFailure(cause, clitext.ErrorLine, clitext.Params{clitext.ParamMessage: "boom"})
	if !errors.Is(err, cause) {
		t.Fatalf("err = %v, want the failure to keep its cause", err)
	}
	if !strings.Contains(err.Error(), `contextDelta.enabled takes true or false, not "yes"`) {
		t.Fatalf("err = %q, want the contextDelta notice", err.Error())
	}
	if strings.Contains(err.Error(), config.DefaultPath()) {
		t.Fatalf("err = %q, tool output must not name the config path", err.Error())
	}
}
