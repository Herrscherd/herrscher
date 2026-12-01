package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/language"
)

func TestConfiguredInstanceIDReportsAnInvalidContextDelta(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("LANG", "en_US.UTF-8")
	t.Setenv(language.EnvVar, "")
	t.Setenv("HERRSCHER_INSTANCE_ID", "")
	state := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", state)
	if err := os.WriteFile(filepath.Join(state, "config.json"), []byte(`{"contextDelta": {"enabled": "yes"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	saved := os.Stderr
	os.Stderr = write
	instance := configuredInstanceID()
	os.Stderr = saved
	if err = write.Close(); err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(read)
	if err != nil {
		t.Fatal(err)
	}
	if instance != "" {
		t.Fatalf("instance = %q, want none for an unreadable config", instance)
	}
	if !strings.Contains(string(out), `contextDelta.enabled takes true or false, not "yes"`) {
		t.Fatalf("stderr = %q, want the contextDelta notice", out)
	}
}

func TestConfiguredInstanceIDStaysQuietForAValidContextDelta(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("HERRSCHER_INSTANCE_ID", "")
	state := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", state)
	if err := os.WriteFile(filepath.Join(state, "config.json"), []byte(`{"instance": "alpha", "contextDelta": {"enabled": true}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := configuredInstanceID(); got != "alpha" {
		t.Fatalf("instance = %q, want the configured one", got)
	}
}
