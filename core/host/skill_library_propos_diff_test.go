package host

import (
	"fmt"
	"strings"
	"testing"
)

func TestAnEmptyAddedFileIsShownAsAdded(t *testing.T) {
	view, changed := fileDiffOf("empty.txt", fileSnapshot{}, newFileSnapshot(nil, false), false, true)
	if !changed || view.State != stateAdded {
		t.Fatalf("empty added file = %+v changed %v, want it shown as added", view, changed)
	}
}

func TestAnEmptyFileRemovedIsShownAsRemoved(t *testing.T) {
	view, changed := fileDiffOf("empty.txt", newFileSnapshot(nil, false), fileSnapshot{}, true, false)
	if !changed || view.State != stateRemoved {
		t.Fatalf("empty removed file = %+v changed %v, want it shown as removed", view, changed)
	}
}

func TestAChangedExecutableBitIsShown(t *testing.T) {
	before := newFileSnapshot([]byte("run\n"), false)
	after := newFileSnapshot([]byte("run\n"), true)
	view, changed := fileDiffOf("run.sh", before, after, true, true)
	if !changed || view.State != stateModify || view.BeforeExec || !view.AfterExec {
		t.Fatalf("exec change = %+v changed %v, want modified with the bit turned on", view, changed)
	}
}

func TestABinaryFileIsSaidBinaryWithBothSizes(t *testing.T) {
	before := newFileSnapshot([]byte{0, 1, 2}, false)
	after := newFileSnapshot([]byte{0, 9, 9, 9, 9}, false)
	view, changed := fileDiffOf("data.bin", before, after, true, true)
	if !changed || !view.Binary || len(view.Lines) != 0 || view.BeforeSize != 3 || view.AfterSize != 5 {
		t.Fatalf("binary change = %+v, want binary with sizes 3 and 5 and no lines", view)
	}
}

func TestAChangeAtTheEndOfALongFileIsShown(t *testing.T) {
	var before, after []string
	for index := range 2000 {
		before = append(before, fmt.Sprintf("line %d", index))
		after = append(after, fmt.Sprintf("line %d", index))
	}
	after[len(after)-1] = "last line changed"
	lines, truncated := proposalLineDiff(strings.Join(before, "\n"), strings.Join(after, "\n"))
	if truncated {
		t.Fatal("a change at the end of a 2000 line file was cut")
	}
	if !hasDiffLine(lines, diffAdded, "last line changed") || !hasDiffLine(lines, diffRemoved, "line 1999") {
		t.Fatalf("diff = %+v, want the changed last line", lines)
	}
	if len(lines) > 12 {
		t.Fatalf("diff has %d lines, want only the change and its context", len(lines))
	}
}

func TestUnchangedLinesAroundAChangeAreCutAndAnnounced(t *testing.T) {
	var before, after []string
	for index := range 50 {
		before = append(before, fmt.Sprintf("line %d", index))
		after = append(after, fmt.Sprintf("line %d", index))
	}
	after[25] = "middle changed"
	lines, _ := proposalLineDiff(strings.Join(before, "\n"), strings.Join(after, "\n"))
	if !hasDiffLine(lines, diffCut, "") {
		t.Fatalf("diff = %+v, want a cut marker around the unchanged lines", lines)
	}
	if hasDiffLine(lines, diffSame, "line 0") {
		t.Fatalf("diff keeps line 0, far from the change: %+v", lines)
	}
}

func hasDiffLine(lines []proposalDiffLine, op, text string) bool {
	for _, line := range lines {
		if line.Op == op && line.Text == text {
			return true
		}
	}
	return false
}

func TestAProposedFileIsReadWholeAndOnlyFromTheProposal(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--body="+skillTestBody("notes", "one"))
	skillTestMustRun(t, h, skillTestAlice, "skill", "propose", "notes", "--body="+skillTestBody("notes", "two"))
	text := skillTestMustRun(t, h, skillTestAlice, "skill", "proposal", "notes", "1", "--file=SKILL.md")
	if !strings.Contains(text, "two") || strings.Contains(text, "one") {
		t.Fatalf("proposed file = %q, want the proposed body only", text)
	}
	if _, err := skillTestRun(t, h, skillTestAlice, "skill", "proposal", "notes", "1", "--file=missing.md"); err == nil || !strings.Contains(err.Error(), "has no file missing.md") {
		t.Fatalf("missing file = %v, want the no-file message", err)
	}
	if _, err := skillTestRun(t, h, skillTestAlice, "skill", "proposal", "notes", "1", "--file=../SKILL.md"); err == nil {
		t.Fatal("a path outside the proposal was read")
	}
}

func TestTheDecisionAndItsReasonAreShownInTheText(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--body="+skillTestBody("notes", "one"))
	skillTestMustRun(t, h, skillTestAlice, "skill", "propose", "notes", "--body="+skillTestBody("notes", "two"))
	skillTestMustRun(t, h, skillTestAlice, "skill", "refuse", "notes", "1", "--reason=off topic")
	text := skillTestMustRun(t, h, skillTestAlice, "skill", "proposal", "notes", "1")
	if !strings.Contains(text, "reason: off topic") || !strings.Contains(text, "refused by") {
		t.Fatalf("refused proposal text = %q, want the reason and who refused it", text)
	}
}

func TestTheStateOfEachFileIsInTheJSON(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--body="+skillTestBody("notes", "one"))
	skillTestMustRun(t, h, skillTestAlice, "skill", "propose", "notes", "--body="+skillTestBody("notes", "two"))
	encoded, err := skillTestJSONRun(principalCtx(t, skillTestAlice), t, h, "skill", "proposal", "notes", "1", "--json")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(encoded, `"file":"SKILL.md","state":"modified"`) {
		t.Fatalf("proposal json = %s, want the file state modified", encoded)
	}
}
