package service

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestNamedEnvFileTurnsARelativePathIntoAnAbsoluteOne(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.WriteFile("herrscher.env", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := NamedEnvFile(clitext.NewMessages(), testConfig("linux"), "herrscher.env")
	if err != nil {
		t.Fatal(err)
	}
	want, err := filepath.Abs("herrscher.env")
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("env file = %q, want the absolute %q so the service finds it from any directory", got, want)
	}
}

func TestNamedEnvFileRefusesAFileThatDoesNotExist(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "absent.env")
	_, err := NamedEnvFile(clitext.NewMessages(), testConfig("linux"), missing)
	if !errors.Is(err, ErrEnvFileMissing) || !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a missing env file must be refused before install, got %v", err)
	}
}
