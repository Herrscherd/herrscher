package skilllibrary

import (
	"fmt"
	"strings"
	"testing"
)

func TestAnEmptyAddedFileIsShownAsAdded(t *testing.T) {
	diff, changed := diffFile("empty.txt", fileSnapshot{}, newFileSnapshot(nil, false), false, true)
	if !changed || diff.Change != FileAdded {
		t.Fatalf("empty added file = %+v changed %v, want it shown as added", diff, changed)
	}
}

func TestAnEmptyFileRemovedIsShownAsRemoved(t *testing.T) {
	diff, changed := diffFile("empty.txt", newFileSnapshot(nil, false), fileSnapshot{}, true, false)
	if !changed || diff.Change != FileRemoved {
		t.Fatalf("empty removed file = %+v changed %v, want it shown as removed", diff, changed)
	}
}

func TestAChangedExecutableBitIsShown(t *testing.T) {
	before := newFileSnapshot([]byte("run\n"), false)
	after := newFileSnapshot([]byte("run\n"), true)
	diff, changed := diffFile("run.sh", before, after, true, true)
	if !changed || diff.Change != FileModified || diff.Before.Executable || !diff.After.Executable {
		t.Fatalf("exec change = %+v changed %v, want modified with the bit turned on", diff, changed)
	}
}

func TestABinaryFileIsSaidBinaryWithBothSizes(t *testing.T) {
	before := newFileSnapshot([]byte{0, 1, 2}, false)
	after := newFileSnapshot([]byte{0, 9, 9, 9, 9}, false)
	diff, changed := diffFile("data.bin", before, after, true, true)
	if !changed || !diff.Binary || len(diff.Lines) != 0 || diff.Before.Bytes != 3 || diff.After.Bytes != 5 {
		t.Fatalf("binary change = %+v, want binary with sizes 3 and 5 and no lines", diff)
	}
}

func TestAChangeAtTheEndOfALongFileIsShown(t *testing.T) {
	var before, after []string
	for index := range 2000 {
		before = append(before, fmt.Sprintf("line %d", index))
		after = append(after, fmt.Sprintf("line %d", index))
	}
	after[len(after)-1] = "last line changed"
	lines, truncated := diffLines(strings.Join(before, "\n"), strings.Join(after, "\n"))
	if truncated {
		t.Fatal("a change at the end of a 2000 line file was cut")
	}
	if !hasDiffLine(lines, LineAdded, "last line changed") || !hasDiffLine(lines, LineRemoved, "line 1999") {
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
	lines, _ := diffLines(strings.Join(before, "\n"), strings.Join(after, "\n"))
	if !hasDiffLine(lines, LineSkipped, "") {
		t.Fatalf("diff = %+v, want a cut marker around the unchanged lines", lines)
	}
	if hasDiffLine(lines, LineSame, "line 0") {
		t.Fatalf("diff keeps line 0, far from the change: %+v", lines)
	}
}

func hasDiffLine(lines []DiffLine, change LineChange, text string) bool {
	for _, line := range lines {
		if line.Change == change && line.Text == text {
			return true
		}
	}
	return false
}

func diffLines(before, after string) ([]DiffLine, bool) {
	ops, cut := lineOps(before, after)
	return keptLines(ops, cut)
}
