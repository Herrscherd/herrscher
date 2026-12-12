package host

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDaemonEnvFileIsTheExplicitVariableAndNeverTheWorkingDirectory(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	project := t.TempDir()
	if err := os.WriteFile(filepath.Join(project, ".env"), []byte("KEY=project\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(project)
	explicit := filepath.Join(t.TempDir(), "daemon.env")
	t.Setenv(envFileVar, explicit)

	if got := daemonEnvFile(); got != explicit {
		t.Fatalf("env verbs must target the explicit daemon file %q, got %q", explicit, got)
	}
}

func TestDaemonEnvFileFallsBackToTheServiceFileWhenNoVariableIsSet(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Chdir(t.TempDir())
	t.Setenv(envFileVar, "")
	service := filepath.Join(home, ".config", "herrscher", "herrscher.env")
	if err := os.MkdirAll(filepath.Dir(service), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(service, []byte("KEY=service\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if got := daemonEnvFile(); got != service {
		t.Fatalf("without a variable the service settings file is the daemon file %q, got %q", service, got)
	}
}

func TestEnvWithoutADaemonFileExplainsTheExport(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Chdir(t.TempDir())
	t.Setenv(envFileVar, "")

	_, err := runEnvVerb(t, daemonEnvFile(), "get", nil)
	if err == nil {
		t.Fatal("env get with no daemon settings file must refuse")
	}
	if !strings.Contains(err.Error(), "export HERRSCHER_ENV_FILE=") {
		t.Fatalf("the refusal must give the exact export, got %q", err.Error())
	}
}

func TestEnvGetReadsTheExplicitDaemonFile(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Chdir(t.TempDir())
	explicit := filepath.Join(t.TempDir(), "daemon.env")
	if err := os.WriteFile(explicit, []byte("HERRSCHER_TARGET_NAME=from-daemon-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(envFileVar, explicit)

	text, err := runEnvVerb(t, daemonEnvFile(), "get", map[string]string{paramKey: "HERRSCHER_TARGET_NAME"})
	if err != nil {
		t.Fatalf("env get must read the explicit daemon file, got %v", err)
	}
	if !strings.Contains(text, "HERRSCHER_TARGET_NAME") {
		t.Fatalf("env get must report the key from the daemon file, got %q", text)
	}
}
