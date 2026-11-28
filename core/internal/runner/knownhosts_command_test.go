package runner

import (
	"slices"
	"testing"
)

func TestHostKeyPolicySwitchesOffKnownHostsCommandWhereOpenSSHHasIt(t *testing.T) {
	policy := SSH{KnownHosts: "/tmp/pinned.known_hosts"}.hostKeyPolicy(t.Context())
	got := slices.Contains(policy, "KnownHostsCommand=none")
	if want := sshAtLeast(t.Context(), knownHostsCommandMajor, knownHostsCommandMinor); got != want {
		t.Fatalf("KnownHostsCommand=none present = %v, ssh supports it = %v", got, want)
	}
}

func TestHostKeyPolicyStillPinsWhenTheHostHasNoKeyRecord(t *testing.T) {
	if policy := (SSH{}).hostKeyPolicy(t.Context()); slices.Contains(policy, "StrictHostKeyChecking=yes") {
		t.Fatalf("a host with no pin must not claim a pinned check, got %q", policy)
	}
}
