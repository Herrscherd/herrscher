//go:build !windows

package host

import (
	"os"
	"strings"
	"testing"
)

const unixSocketPathLimit = 108

func TestTheShortRootIsTmpWhateverTMPDIRIs(t *testing.T) {
	if base := shortRootBase(func(string) bool { return true }, "/a/very/long/tmpdir"); base != shortRootPreferred {
		t.Fatalf("shortRootBase with /tmp present = %q, want %q: TMPDIR must not be followed", base, shortRootPreferred)
	}
}

func TestTheShortRootFallsBackOnlyWhenTmpIsMissing(t *testing.T) {
	if base := shortRootBase(func(string) bool { return false }, "/fallback"); base != "/fallback" {
		t.Fatalf("shortRootBase without /tmp = %q, want the fallback", base)
	}
}

func TestTheCommandSocketRootDoesNotFollowALongTMPDIR(t *testing.T) {
	t.Setenv("TMPDIR", "/"+strings.Repeat("long-tmpdir-", 40))
	dir, err := makeShortRoot()
	if err != nil {
		t.Fatalf("makeShortRoot: %v", err)
	}
	t.Cleanup(func() {
		if removeErr := os.RemoveAll(dir); removeErr != nil {
			t.Error(removeErr)
		}
	})
	const socketNameRoom = 60
	if len(dir) > unixSocketPathLimit-socketNameRoom {
		t.Fatalf("the socket root %q is %d bytes: a long TMPDIR must not reach the socket path", dir, len(dir))
	}
}
