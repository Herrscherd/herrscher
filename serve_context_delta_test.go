package main

import (
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestConfiguredInstanceIDReadsTheInstanceBesideAContextDeltaReadAsOff(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("HERRSCHER_INSTANCE_ID", "")
	state := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", state)
	if err := os.WriteFile(filepath.Join(state, "config.json"), []byte(`{"instance": "alpha", "contextDelta": {"enabled": "yes"}}`), 0o600); err != nil {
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
	if instance != "alpha" || len(out) != 0 {
		t.Fatalf("instance = %q, stderr = %q, want alpha and nothing on stderr", instance, out)
	}
}
