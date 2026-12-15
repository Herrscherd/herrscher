package supervisor

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func fakeSSHRunningLocally(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake ssh is a shell script")
	}
	dir := t.TempDir()
	body := "#!/bin/sh\nif [ \"$1\" = -V ]; then echo 'OpenSSH_9.9p1' >&2; exit 0; fi\nfor last; do :; done\nexec sh -c \"$last\"\n"
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestAPinnedHostWithoutItsKnownHostsFileIsRefused(t *testing.T) {
	s := &Supervisor{hosts: func(string) (Placement, bool) {
		return Placement{SSH: "me@build1", Bin: "/home/me/.herrscher/bin/herrscher", HostKey: "SHA256:a"}, true
	}}
	_, err := s.placementFor(state.Session{Name: "s1", Host: "build1"})
	if !errors.Is(err, errHostNotPinned) {
		t.Fatalf("a pinned host with no known_hosts must be refused, not fall back to the operator's known_hosts, got %v", err)
	}
}

func TestTheRecordedBinaryIsVerifiedAtEverySessionLaunch(t *testing.T) {
	fakeSSHRunningLocally(t)
	bin := filepath.Join(t.TempDir(), "herrscher")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	digest, err := runner.FileSHA256(bin)
	if err != nil {
		t.Fatal(err)
	}
	s := remoteSupervisor(t)
	s.verifyBinary = runner.VerifyBinaryOver
	s.SetHostLookup(func(string) (Placement, bool) {
		return Placement{SSH: "me@build1", Bin: bin, BinSHA256: digest}, true
	})
	sess := state.Session{Name: "s1", ChannelID: "c1", Cmd: "banyan", Host: "build1", Dir: "/srv/work/proj"}
	if _, launchErr := s.bridgeCommand(context.Background(), sess); launchErr != nil {
		t.Fatalf("the recorded binary must launch, got %v", launchErr)
	}
	if writeErr := os.WriteFile(bin, []byte("#!/bin/sh\necho tampered\n"), 0o755); writeErr != nil {
		t.Fatal(writeErr)
	}
	_, err = s.bridgeCommand(context.Background(), sess)
	if !errors.Is(err, runner.ErrBinaryChanged) {
		t.Fatalf("a binary changed since it was recorded must refuse the launch, got %v", err)
	}
}
