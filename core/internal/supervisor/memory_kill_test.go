//go:build !windows

package supervisor

import (
	"errors"
	"os/exec"
	"testing"
)

func exitOf(t *testing.T, script string) error {
	t.Helper()
	return exec.CommandContext(t.Context(), "sh", "-c", script).Run()
}

func TestMemoryKilledRecognisesASigkillAndExit137(t *testing.T) {
	for _, script := range []string{"kill -9 $$", "exit 137"} {
		if err := exitOf(t, script); !MemoryKilled(err) {
			t.Fatalf("%q ended with %v, want it read as a memory kill", script, err)
		}
	}
}

func TestMemoryKilledIgnoresAnOrdinaryFailure(t *testing.T) {
	for _, err := range []error{exitOf(t, "exit 1"), exitOf(t, "kill -TERM $$"), errors.New("cannot launch"), nil} {
		if MemoryKilled(err) {
			t.Fatalf("%v read as a memory kill, want an ordinary end", err)
		}
	}
}
