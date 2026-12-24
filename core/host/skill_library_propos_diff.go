package host

import (
	"bytes"
	"io/fs"
	"strings"
	"unicode/utf8"
)

const (
	maxDiffCells = 1 << 20
	maxDiffLines = 400
	diffContext  = 3
	diffSame     = " "
	diffAdded    = "+"
	diffRemoved  = "-"
	diffCut      = "~"
	stateAdded   = "added"
	stateRemoved = "removed"
	stateModify  = "modified"
)

type proposalDiffLine struct {
	Op   string `json:"op"`
	Text string `json:"text"`
}

type fileDiffView struct {
	File       string             `json:"file"`
	State      string             `json:"state"`
	Binary     bool               `json:"binary"`
	BeforeSize int                `json:"before_bytes"`
	AfterSize  int                `json:"after_bytes"`
	BeforeExec bool               `json:"executable_before"`
	AfterExec  bool               `json:"executable_after"`
	Lines      []proposalDiffLine `json:"lines"`
	Truncated  bool               `json:"truncated"`
}

type fileSnapshot struct {
	text       string
	binary     bool
	size       int
	executable bool
}

func newFileSnapshot(payload []byte, executable bool) fileSnapshot {
	return fileSnapshot{
		text:       string(payload),
		binary:     bytes.IndexByte(payload, 0) >= 0 || !utf8.Valid(payload),
		size:       len(payload),
		executable: executable,
	}
}

func fileSnapshotsOf(fsys fs.FS) (map[string]fileSnapshot, error) {
	snapshots := make(map[string]fileSnapshot)
	err := fs.WalkDir(fsys, ".", func(file string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() {
			return walkErr
		}
		payload, err := fs.ReadFile(fsys, file)
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		snapshots[file] = newFileSnapshot(payload, info.Mode()&0o111 != 0)
		return nil
	})
	return snapshots, err
}

func fileDiffOf(file string, before, after fileSnapshot, inBefore, inAfter bool) (fileDiffView, bool) {
	view := fileDiffView{
		File:       file,
		Binary:     before.binary || after.binary,
		BeforeSize: before.size,
		AfterSize:  after.size,
		BeforeExec: before.executable,
		AfterExec:  after.executable,
	}
	switch {
	case !inBefore:
		view.State = stateAdded
	case !inAfter:
		view.State = stateRemoved
	case before.text == after.text && before.executable == after.executable:
		return fileDiffView{}, false
	default:
		view.State = stateModify
	}
	if !view.Binary && before.text != after.text {
		view.Lines, view.Truncated = proposalLineDiff(before.text, after.text)
	}
	return view, true
}

func proposalLineDiff(before, after string) ([]proposalDiffLine, bool) {
	left, right := splitDiffLines(before), splitDiffLines(after)
	head := commonPrefixLen(left, right)
	ops := sameLines(left[:head])
	left, right = left[head:], right[head:]
	tail := commonSuffixLen(left, right)
	middle, cut := middleLineDiff(left[:len(left)-tail], right[:len(right)-tail])
	ops = append(ops, middle...)
	ops = append(ops, sameLines(left[len(left)-tail:])...)
	kept := keepAroundChanges(ops)
	if len(kept) > maxDiffLines {
		return kept[:maxDiffLines], true
	}
	return kept, cut
}

func splitDiffLines(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

func commonPrefixLen(left, right []string) int {
	count := 0
	for count < len(left) && count < len(right) && left[count] == right[count] {
		count++
	}
	return count
}

func commonSuffixLen(left, right []string) int {
	count := 0
	for count < len(left) && count < len(right) && left[len(left)-1-count] == right[len(right)-1-count] {
		count++
	}
	return count
}

func sameLines(lines []string) []proposalDiffLine {
	ops := make([]proposalDiffLine, 0, len(lines))
	for _, line := range lines {
		ops = append(ops, proposalDiffLine{Op: diffSame, Text: line})
	}
	return ops
}

func middleLineDiff(left, right []string) ([]proposalDiffLine, bool) {
	if len(left)*len(right) > maxDiffCells {
		return nil, true
	}
	common := commonLines(left, right)
	var lines []proposalDiffLine
	leftAt, rightAt := 0, 0
	for leftAt < len(left) || rightAt < len(right) {
		switch {
		case leftAt < len(left) && rightAt < len(right) && left[leftAt] == right[rightAt]:
			lines = append(lines, proposalDiffLine{Op: diffSame, Text: left[leftAt]})
			leftAt++
			rightAt++
		case rightAt < len(right) && (leftAt == len(left) || common[leftAt][rightAt+1] >= common[leftAt+1][rightAt]):
			lines = append(lines, proposalDiffLine{Op: diffAdded, Text: right[rightAt]})
			rightAt++
		default:
			lines = append(lines, proposalDiffLine{Op: diffRemoved, Text: left[leftAt]})
			leftAt++
		}
	}
	return lines, false
}

func keepAroundChanges(ops []proposalDiffLine) []proposalDiffLine {
	kept := make([]bool, len(ops))
	for index := range ops {
		if ops[index].Op == diffSame {
			continue
		}
		for near := max(0, index-diffContext); near <= min(len(ops)-1, index+diffContext); near++ {
			kept[near] = true
		}
	}
	var out []proposalDiffLine
	for index := range ops {
		switch {
		case kept[index]:
			out = append(out, ops[index])
		case index == 0 || kept[index-1]:
			out = append(out, proposalDiffLine{Op: diffCut})
		}
	}
	return out
}

func commonLines(left, right []string) [][]int {
	table := make([][]int, len(left)+1)
	for row := range table {
		table[row] = make([]int, len(right)+1)
	}
	for row := len(left) - 1; row >= 0; row-- {
		for col := len(right) - 1; col >= 0; col-- {
			if left[row] == right[col] {
				table[row][col] = table[row+1][col+1] + 1
			} else {
				table[row][col] = max(table[row+1][col], table[row][col+1])
			}
		}
	}
	return table
}
