package runner

import (
	"context"
	"errors"
	"slices"
	"testing"
)

const (
	wantKex      = "KexAlgorithms=mlkem768x25519-sha256,sntrup761x25519-sha512"
	wantHostKeys = "HostKeyAlgorithms=ssh-ed25519,rsa-sha2-512"
	wantPubkeys  = "PubkeyAcceptedAlgorithms=ssh-ed25519,rsa-sha2-512"
)

func hasOption(args []string, option string) bool {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "-o" && args[i+1] == option {
			return true
		}
	}
	return false
}

func TestSSHCommandCarriesTheAlgorithmOptions(t *testing.T) {
	cmd := SSH{Target: "me@build1", Version: fixedVersion(10, 6)}.Command(context.Background(), "", "true")
	if cmd.Err != nil {
		t.Fatal(cmd.Err)
	}
	for _, want := range []string{wantKex, wantHostKeys, wantPubkeys} {
		if !hasOption(cmd.Args, want) {
			t.Errorf("ssh arguments %v lack -o %s", cmd.Args, want)
		}
	}
}

func TestSSHCommandOnOlderOpenSSHDropsMLKEMFromTheList(t *testing.T) {
	cmd := SSH{Target: "me@build1", Version: fixedVersion(9, 6)}.Command(context.Background(), "", "true")
	if !hasOption(cmd.Args, "KexAlgorithms=sntrup761x25519-sha512@openssh.com") {
		t.Fatalf("OpenSSH 9.6 must be offered the suffixed sntrup761 alone, got %v", cmd.Args)
	}
}

func TestSSHCommandOnOpenSSH85UsesTheSuffixedSntrup(t *testing.T) {
	cmd := SSH{Target: "me@build1", Version: fixedVersion(8, 5)}.Command(context.Background(), "", "true")
	if !hasOption(cmd.Args, "KexAlgorithms=sntrup761x25519-sha512@openssh.com") {
		t.Fatalf("OpenSSH 8.5 must be offered the suffixed sntrup761 alone, got %v", cmd.Args)
	}
}

func TestSSHCommandRefusesAnOldOpenSSH(t *testing.T) {
	cmd := SSH{Target: "me@build1", Version: fixedVersion(8, 4)}.Command(context.Background(), "", "true")
	if !errors.Is(cmd.Err, ErrSSHTooOld) {
		t.Fatalf("command error = %v, want ErrSSHTooOld", cmd.Err)
	}
}

func TestSSHCopyCarriesTheAlgorithmOptions(t *testing.T) {
	cmd := SSH{Target: "me@build1", Version: fixedVersion(10, 6)}.Copy(context.Background(), "/tmp/a", "/home/me/bin/herrscher")
	if !hasOption(cmd.Args, wantKex) || !hasOption(cmd.Args, wantHostKeys) || !hasOption(cmd.Args, wantPubkeys) {
		t.Fatalf("scp arguments %v lack the algorithm options", cmd.Args)
	}
}

func TestClearForwardsCarriesTheAlgorithmOptions(t *testing.T) {
	s := SSH{Target: "me@build1", Version: fixedVersion(10, 6), Forwards: []Forward{{Remote: "/run/user/1000/s.sock", Local: "/tmp/x"}}}
	cmd := s.ClearForwards(context.Background())
	if !hasOption(cmd.Args, wantKex) {
		t.Fatalf("clear arguments %v lack the kex option", cmd.Args)
	}
}

func TestScanArgsCarryTheAlgorithmOptions(t *testing.T) {
	args, err := scanArgs(t.Context(), "/tmp/learned", fixedVersion(10, 6))
	if err != nil {
		t.Fatal(err)
	}
	if !hasOption(args, wantKex) || !hasOption(args, wantHostKeys) || !hasOption(args, wantPubkeys) {
		t.Fatalf("host key scan arguments %v lack the algorithm options", args)
	}
	if !slices.Contains(args, "StrictHostKeyChecking=accept-new") {
		t.Fatalf("host key scan must keep learning the key, got %v", args)
	}
}

func TestScanArgsRefuseAnOldOpenSSH(t *testing.T) {
	if _, err := scanArgs(t.Context(), "/tmp/learned", fixedVersion(8, 4)); !errors.Is(err, ErrSSHTooOld) {
		t.Fatalf("scan error = %v, want ErrSSHTooOld", err)
	}
}
