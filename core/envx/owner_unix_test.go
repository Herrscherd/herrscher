//go:build unix

package envx

import (
	"errors"
	"os"
	"testing"
)

func TestTheHomeOfAnotherUserAddsNothingToThePath(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root owns the root directory")
	}
	setHome(t, "/")
	t.Setenv("PATH", "system")

	if err := ReachUserCommands(); !errors.Is(err, errForeignHome) {
		t.Fatalf("err = %v, want errForeignHome", err)
	}

	if os.Getenv("PATH") != "system" {
		t.Fatalf("PATH = %q, want it untouched", os.Getenv("PATH"))
	}
}
