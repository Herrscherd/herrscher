//go:build !windows

package host

import (
	"os"
	"strings"
	"testing"
)

const unixSocketPathLimit = 108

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
