package sshpolicy

import (
	"slices"
	"testing"
)

func TestSSHAsksNothingAndWaitsTenSecondsForAHost(t *testing.T) {
	want := []string{"-o", "BatchMode=yes", "-o", "ConnectTimeout=10"}
	if got := Options(); !slices.Equal(got, want) {
		t.Fatalf("Options() = %q, want %q", got, want)
	}
}

func TestGitReachesARemoteUnderTheSamePolicy(t *testing.T) {
	const want = "ssh -o BatchMode=yes -o ConnectTimeout=10"
	if got := GitCommand(); got != want {
		t.Fatalf("GitCommand() = %q, want %q", got, want)
	}
}
