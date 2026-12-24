package host

import (
	"strings"
	"testing"
)

const skillTestHostileBody = "line1\n\tindented\x1b[2Jcleared\r\n"

func TestASkillShownToThePersonKeepsItsLinesAndLosesItsControls(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--body="+skillTestBody("notes", skillTestHostileBody))
	shown := skillTestMustRun(t, h, skillTestAlice, "skill", "show", "notes")
	assertPrintable(t, "skill show", shown)
	if !strings.Contains(shown, "line1\n") || !strings.Contains(shown, "\tindented") {
		t.Fatalf("show = %q, want the body lines and tabulations kept", shown)
	}
	if !strings.Contains(shown, `\x1b[2J`) {
		t.Fatalf("show = %q, want the escape sequence written out", shown)
	}
}

func TestAProposalAndItsNoteAreShownWithoutRawControls(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--body="+skillTestBody("notes", "one"))
	skillTestMustRun(t, h, skillTestAlice, "skill", "propose", "notes", "--note=first\n- fake diff line\x1b[31m", "--body="+skillTestBody("notes", skillTestHostileBody))
	text := skillTestMustRun(t, h, skillTestAlice, "skill", "proposal", "notes", "1")
	assertPrintable(t, "skill proposal", text)
	if strings.Contains(text, "\n- fake diff line") {
		t.Fatalf("proposal = %q, a line break in the note made a diff line", text)
	}
	if !strings.Contains(text, "first") || !strings.Contains(text, "\tindented") {
		t.Fatalf("proposal = %q, want the note and the proposed lines", text)
	}
	encoded, err := skillTestJSONRun(principalCtx(t, skillTestAlice), t, h, "skill", "proposal", "notes", "1", "--json")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(encoded, `"note":"first\n- fake diff line\u001b[31m"`) {
		t.Fatalf("proposal JSON = %s, want the note unchanged", encoded)
	}
}

func TestAProposedFileIsShownWithoutRawControls(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--body="+skillTestBody("notes", "one"))
	skillTestMustRun(t, h, skillTestAlice, "skill", "propose", "notes", "--body="+skillTestBody("notes", skillTestHostileBody))
	text := skillTestMustRun(t, h, skillTestAlice, "skill", "proposal", "notes", "1", "--file=SKILL.md")
	assertPrintable(t, "skill proposal --file", text)
	if !strings.Contains(text, "\tindented") || !strings.Contains(text, `\x1b[2J`) {
		t.Fatalf("file = %q, want the tabulation kept and the escape written out", text)
	}
}

func TestAVersionNoteIsShownWithoutRawControls(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--note=start\x1b[31m\nsecond", "--body="+skillTestBody("notes", "one"))
	text := skillTestMustRun(t, h, skillTestAlice, "skill", "versions", "notes")
	assertPrintable(t, "skill versions", text)
	if strings.Contains(text, "\nsecond") {
		t.Fatalf("versions = %q, a line break in the note made a new line", text)
	}
}

func assertPrintable(t *testing.T, what, text string) {
	t.Helper()
	if strings.ContainsAny(text, "\x1b\r") {
		t.Fatalf("%s = %q, a raw escape or carriage return reached the terminal", what, text)
	}
}
