package skillcmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAnAcceptThatCannotCloseItsProposalSaysTheVersionIsActive(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", "one"))
	b.mustRun(t, alice, "propose", "notes", "--body="+markdown("notes", "two"))
	proposalDir := filepath.Join(b.root, "notes", "proposals", "1")
	if err := os.Chmod(proposalDir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(proposalDir, 0o700); err != nil {
			t.Error(err)
		}
	})
	_, err := b.run(t, alice, "accept", "notes", "1")
	if err == nil {
		t.Fatal("accept with an unwritable proposal succeeded")
	}
	for _, want := range []string{"version 2 of notes is active", "proposal 1 stays open", "skill refuse notes 1"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("accept = %q, want it to contain %q", err, want)
		}
	}
	if strings.Contains(err.Error(), b.root) {
		t.Fatalf("accept = %q, a server path reached the person", err)
	}
	encoded := b.mustRunJSON(t, alice, "proposal", "notes", "1")
	if !strings.Contains(encoded, `"status":"open"`) {
		t.Fatalf("proposal after the partial accept = %s, want status open", encoded)
	}
}

func TestAPlainOrgMemberProposesButCannotAcceptOrRefuse(t *testing.T) {
	b := newBench(t)
	b.org(t, acme, circle{writers: []string{aliceOwner}, readers: []string{bobOwner}})
	b.mustRun(t, alice, "create", "team", "--owner", "org:"+acme, "--body="+markdown("team", "one"))
	b.mustRun(t, bob, "propose", "team", "--body="+markdown("team", "two"))
	for _, verb := range [][]string{{"accept", "team", "1"}, {"refuse", "team", "1"}} {
		_, err := b.run(t, bob, verb[0], verb[1:]...)
		if err == nil || !strings.Contains(err.Error(), "you may not change skill team") {
			t.Fatalf("plain member %v = %v, want the may-not-change message", verb, err)
		}
	}
	text := b.mustRun(t, alice, "show", "team")
	if !strings.Contains(text, "version 1") || strings.Contains(text, "version 2") {
		t.Fatalf("show after a plain member's decisions = %q, want version 1 only", text)
	}
	encoded := b.mustRunJSON(t, bob, "proposal", "team", "1")
	if !strings.Contains(encoded, `"status":"open"`) {
		t.Fatalf("proposal after a plain member's decisions = %s, want status open", encoded)
	}
}

func TestAMalformedNumberOnAHiddenSkillSaysTheSameAsOnAVisibleOne(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", "private"))
	_, visible := b.run(t, alice, "proposal", "notes", "abc")
	if visible == nil || !strings.Contains(visible.Error(), "abc is not a proposal number") {
		t.Fatalf("malformed number for the owner = %v, want the not-a-proposal-number message", visible)
	}
	for _, name := range []string{"notes", "ghost"} {
		_, hidden := b.run(t, bob, "proposal", name, "abc")
		if hidden == nil || hidden.Error() != visible.Error() {
			t.Fatalf("malformed number on %s for a stranger = %v, want exactly %v", name, hidden, visible)
		}
	}
}
