package runner

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestAHostOfferingNoSupportedKeyTypeIsRefusedWithATypedError(t *testing.T) {
	stderr := "Unable to negotiate with 10.0.0.7 port 22: no matching host key type found. Their offer: ecdsa-sha2-nistp256"
	if err := scanFailure(stderr, nil); !errors.Is(err, ErrHostKeyTypeUnsupported) {
		t.Fatalf("a host offering only ECDSA = %v, want ErrHostKeyTypeUnsupported", err)
	}
}

func TestAPinnedECDSAHostFailsWithTheTypedError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "known_hosts")
	if err := os.WriteFile(path, []byte("build1 ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTY=\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	transport := SSH{Target: "me@build1", KnownHosts: path}
	failure := &exec.ExitError{Stderr: []byte("me@build1: Host key verification failed.\n")}
	if err := transport.commandError(failure); !errors.Is(err, ErrPinnedHostKeyECDSA) {
		t.Fatalf("a verification failure on an ECDSA pin = %v, want ErrPinnedHostKeyECDSA", err)
	}
}

func TestAVerificationFailureOnAnEd25519PinIsNotTheECDSAError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "known_hosts")
	if err := os.WriteFile(path, []byte("build1 ssh-ed25519 AAAAC3NzaC1lZDI1NTE5\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	transport := SSH{Target: "me@build1", KnownHosts: path}
	failure := &exec.ExitError{Stderr: []byte("me@build1: Host key verification failed.\n")}
	if err := transport.commandError(failure); errors.Is(err, ErrPinnedHostKeyECDSA) {
		t.Fatalf("an ed25519 pin must not read as an ECDSA one: %v", err)
	}
}
