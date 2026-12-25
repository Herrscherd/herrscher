package skillcmd

import (
	"strings"
	"testing"
)

const hostileBody = "line1\n\tindented\x1b[2Jcleared\r\n"

func TestASkillShownToThePersonKeepsItsLinesAndLosesItsControls(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", hostileBody))
	shown := b.mustRun(t, alice, "show", "notes")
	assertPrintable(t, "skill show", shown)
	if !strings.Contains(shown, "line1\n") || !strings.Contains(shown, "\tindented") {
		t.Fatalf("show = %q, want the body lines and tabulations kept", shown)
	}
	if !strings.Contains(shown, `\x1b[2J`) {
		t.Fatalf("show = %q, want the escape sequence written out", shown)
	}
}

func TestAProposalAndItsNoteAreShownWithoutRawControls(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", "one"))
	b.mustRun(t, alice, "propose", "notes", "--note=first\n- fake diff line\x1b[31m", "--body="+markdown("notes", hostileBody))
	text := b.mustRun(t, alice, "proposal", "notes", "1")
	assertPrintable(t, "skill proposal", text)
	if strings.Contains(text, "\n- fake diff line") {
		t.Fatalf("proposal = %q, a line break in the note made a diff line", text)
	}
	if !strings.Contains(text, "first") || !strings.Contains(text, "\tindented") {
		t.Fatalf("proposal = %q, want the note and the proposed lines", text)
	}
	encoded := b.mustRunJSON(t, alice, "proposal", "notes", "1")
	if !strings.Contains(encoded, `"note":"first\n- fake diff line\u001b[31m"`) {
		t.Fatalf("proposal JSON = %s, want the note unchanged", encoded)
	}
}

func TestAProposedFileIsShownWithoutRawControls(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", "one"))
	b.mustRun(t, alice, "propose", "notes", "--body="+markdown("notes", hostileBody))
	text := b.mustRun(t, alice, "proposal", "notes", "1", "--file=SKILL.md")
	assertPrintable(t, "skill proposal --file", text)
	if !strings.Contains(text, "\tindented") || !strings.Contains(text, `\x1b[2J`) {
		t.Fatalf("file = %q, want the tabulation kept and the escape written out", text)
	}
}

func TestAVersionNoteIsShownWithoutRawControls(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "notes", "--note=start\x1b[31m\nsecond", "--body="+markdown("notes", "one"))
	text := b.mustRun(t, alice, "versions", "notes")
	assertPrintable(t, "skill versions", text)
	if strings.Contains(text, "\nsecond") {
		t.Fatalf("versions = %q, a line break in the note made a new line", text)
	}
}
