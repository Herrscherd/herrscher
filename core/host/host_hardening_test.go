package host

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/runner"
)

const zeroDigest = "0000000000000000000000000000000000000000000000000000000000000000"

func fakeSSH(t *testing.T, body string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake ssh is a shell script")
	}
	dir := t.TempDir()
	script := "#!/bin/sh\nif [ \"$1\" = \"-V\" ]; then echo OpenSSH_10.6p2 >&2; exit 0; fi\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestBinaryCheckAtAdmissionRetriesOnlyWhenSSHCannotReach(t *testing.T) {
	cases := []struct {
		name            string
		body            string
		wantUnreachable bool
		wantErr         error
	}{
		{"ssh cannot reach the host", "exit 255", true, nil},
		{"the digest tool fails on the host", "exit 1", false, runner.ErrDigestCommand},
		{"the digest answers nothing usable", "echo nothing-usable", false, runner.ErrDigestUnreadable},
		{"the digest differs from the record", "echo " + zeroDigest + "  /bin/herrscher", false, runner.ErrBinaryChanged},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fakeSSH(t, tc.body)
			p := productionPlacerWithLayout(t, fleet.Host{AllProjects: true, Name: "build1", SSH: "me@build1", Bin: "/bin/herrscher", BinSHA256: strings.Repeat("f", 64), HostKey: testPinnedKey, KnownHosts: "/nowhere/known_hosts"}, testRuntime(t))
			_, err := p.Ready(t.Context(), "build1")
			if err == nil {
				t.Fatal("a binary that cannot be confirmed must refuse the launch")
			}
			if got := errors.Is(err, fleet.ErrUnreachable); got != tc.wantUnreachable {
				t.Fatalf("unreachable = %v, want %v: %v", got, tc.wantUnreachable, err)
			}
			if tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
				t.Fatalf("want %v, got %v", tc.wantErr, err)
			}
		})
	}
}
