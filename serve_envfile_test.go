package main

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/language"
)

func TestRunServeTakesTheStateDirOfItsEnvFileForStateAndConfig(t *testing.T) {
	clearPublishedLanguage(t)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("HERRSCHER_STATE_DIR", "")
	if err := os.Unsetenv("HERRSCHER_STATE_DIR"); err != nil {
		t.Fatal(err)
	}
	stateDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(stateDir, "config.json"), []byte(`{"cmd":"from-env-file-dir"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	envFile := filepath.Join(t.TempDir(), "herrscher.env")
	if err := os.WriteFile(envFile, []byte("HERRSCHER_STATE_DIR="+stateDir+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var servedCmd, servedState string
	capture := func(_ context.Context, _ host.RuntimeLayout, _ *clitext.Messages, _ *host.Messages, _ []string, cfg config.Config, _ language.Languages) error {
		servedCmd = cfg.Cmd
		servedState = host.DefaultStatePath()
		return nil
	}
	args := []string{"--env-file", envFile}
	if err := runServe(context.Background(), testRuntime(t), testMessages(), host.NewMessages(), args, capture); err != nil {
		t.Fatal(err)
	}
	if servedCmd != "from-env-file-dir" {
		t.Fatalf("serve config cmd = %q, want the config.json of the env file's state dir", servedCmd)
	}
	if want := filepath.Join(stateDir, "state.json"); servedState != want {
		t.Fatalf("serve state default = %q, want %q", servedState, want)
	}
}

func TestRunServeRefusesAnEnvFileThatIsMissing(t *testing.T) {
	served := false
	capture := func(context.Context, host.RuntimeLayout, *clitext.Messages, *host.Messages, []string, config.Config, language.Languages) error {
		served = true
		return nil
	}
	args := []string{"--env-file", filepath.Join(t.TempDir(), "absent.env")}
	err := runServe(context.Background(), testRuntime(t), testMessages(), host.NewMessages(), args, capture)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("serve --env-file on a missing file must fail, got %v", err)
	}
	if served {
		t.Fatal("serve must not start when its env file is missing")
	}
}
