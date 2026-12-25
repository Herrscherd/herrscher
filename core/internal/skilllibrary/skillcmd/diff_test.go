package skillcmd

import (
	"strings"
	"testing"
)

func TestAProposedFileIsReadWholeAndOnlyFromTheProposal(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", "one"))
	b.mustRun(t, alice, "propose", "notes", "--body="+markdown("notes", "two"))
	text := b.mustRun(t, alice, "proposal", "notes", "1", "--file=SKILL.md")
	if !strings.Contains(text, "two") || strings.Contains(text, "one") {
		t.Fatalf("proposed file = %q, want the proposed body only", text)
	}
	if _, err := b.run(t, alice, "proposal", "notes", "1", "--file=missing.md"); err == nil || !strings.Contains(err.Error(), "has no file missing.md") {
		t.Fatalf("missing file = %v, want the no-file message", err)
	}
	if _, err := b.run(t, alice, "proposal", "notes", "1", "--file=../SKILL.md"); err == nil {
		t.Fatal("a path outside the proposal was read")
	}
}

func TestTheDecisionAndItsReasonAreShownInTheText(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", "one"))
	b.mustRun(t, alice, "propose", "notes", "--body="+markdown("notes", "two"))
	b.mustRun(t, alice, "refuse", "notes", "1", "--reason=off topic")
	text := b.mustRun(t, alice, "proposal", "notes", "1")
	if !strings.Contains(text, "reason: off topic") || !strings.Contains(text, "refused by") {
		t.Fatalf("refused proposal text = %q, want the reason and who refused it", text)
	}
}

func TestTheStateOfEachFileIsInTheJSON(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", "one"))
	b.mustRun(t, alice, "propose", "notes", "--body="+markdown("notes", "two"))
	encoded := b.mustRunJSON(t, alice, "proposal", "notes", "1")
	if !strings.Contains(encoded, `"file":"SKILL.md","state":"modified"`) {
		t.Fatalf("proposal json = %s, want the file state modified", encoded)
	}
}
