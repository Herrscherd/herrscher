package runner

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func generatedHostKey(t *testing.T, keyType, bits string) HostKey {
	t.Helper()
	path := filepath.Join(t.TempDir(), "key")
	if out, err := exec.CommandContext(context.Background(), "ssh-keygen", "-q", "-t", keyType, "-b", bits, "-N", "", "-f", path).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v: %s", err, out)
	}
	public, err := os.ReadFile(path + ".pub")
	if err != nil {
		t.Fatal(err)
	}
	key, err := ParseHostKey("host.example " + strings.TrimSpace(string(public)))
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func TestAnRSAHostKeyUnder3072BitsIsRefused(t *testing.T) {
	key := generatedHostKey(t, "rsa", "2048")
	err := CheckHostKeyStrength(context.Background(), key)
	if !errors.Is(err, ErrRSAKeyTooShort) {
		t.Fatalf("a 2048-bit RSA host key must be refused with ErrRSAKeyTooShort, got %v", err)
	}
}

func TestAnRSAHostKeyOf3072BitsIsAccepted(t *testing.T) {
	key := generatedHostKey(t, "rsa", "3072")
	if err := CheckHostKeyStrength(context.Background(), key); err != nil {
		t.Fatalf("a 3072-bit RSA host key must be accepted, got %v", err)
	}
}

func TestAnEd25519HostKeyIsNotMeasured(t *testing.T) {
	key := HostKey{Type: "ssh-ed25519", Line: "host.example ssh-ed25519 AAAA"}
	if err := CheckHostKeyStrength(context.Background(), key); err != nil {
		t.Fatalf("an ed25519 host key passes without a size check, got %v", err)
	}
}
