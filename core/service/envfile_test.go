package service

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestNamedEnvFileTurnsARelativePathThatDoesNotExistYetIntoAnAbsoluteOne(t *testing.T) {
	t.Chdir(t.TempDir())
	got, err := NamedEnvFile(clitext.NewMessages(), testConfig("linux"), filepath.Join("secrets", "herrscher.env"))
	if err != nil {
		t.Fatal(err)
	}
	want, err := filepath.Abs(filepath.Join("secrets", "herrscher.env"))
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("env file = %q, want the absolute %q so the service finds it from any directory", got, want)
	}
}

func TestNamedEnvFileRefusesADirectoryOrAFolderBlockedByAFile(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "blocker")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for path, cause := range map[string]error{
		dir: ErrEnvFileIsDirectory,
		filepath.Join(blocker, "nested", "herrscher.env"): ErrEnvFileParentNotDirectory,
	} {
		if _, err := NamedEnvFile(clitext.NewMessages(), testConfig("linux"), path); !errors.Is(err, ErrEnvFileUnusable) || !errors.Is(err, cause) {
			t.Fatalf("env file %q = %v, want it refused with %v", path, err, cause)
		}
	}
}

func TestInstallWritesThePrivateTemplateAtANamedEnvFileThatDoesNotExistYet(t *testing.T) {
	cfg := testConfig("linux")
	named, err := NamedEnvFile(clitext.NewMessages(), cfg, filepath.Join(t.TempDir(), "fresh", "herrscher.env"))
	if err != nil {
		t.Fatal(err)
	}
	cfg.EnvFile = named
	if writeErr := writeFile(clitext.NewMessages(), envFileWrite(cfg)); writeErr != nil {
		t.Fatal(writeErr)
	}
	info, err := os.Stat(named)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != privateFileMode {
		t.Fatalf("env file template mode = %v, want %v", info.Mode().Perm(), os.FileMode(privateFileMode))
	}
}
