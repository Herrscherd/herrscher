package skilllibrary

import (
	"bytes"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	maxDiffCells = 1 << 20
	maxDiffLines = 400
	diffContext  = 3
)

// LineChange says what became of one line of a file.
type LineChange uint8

// The changes of a line. LineSkipped stands for the unchanged lines left out between two changes.
const (
	LineSame LineChange = iota + 1
	LineAdded
	LineRemoved
	LineSkipped
)

// DiffLine is one line of a comparison.
type DiffLine struct {
	Change LineChange
	Text   string
}

// FileChange says what became of one file of a skill.
type FileChange uint8

// The changes of a file.
const (
	FileAdded FileChange = iota + 1
	FileRemoved
	FileModified
)

// FileFacts is the size and the mode of one side of a comparison.
type FileFacts struct {
	Bytes      int
	Executable bool
}

// FileDiff compares one file of the current version of a skill with the same file of a proposal. A binary file has no Lines, and Truncated says that some lines are missing.
type FileDiff struct {
	File      string
	Change    FileChange
	Binary    bool
	Before    FileFacts
	After     FileFacts
	Lines     []DiffLine
	Truncated bool
	Section   string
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

func diffFile(file string, before, after fileSnapshot, inBefore, inAfter bool) (FileDiff, bool) {
	diff := FileDiff{
		File:   file,
		Binary: before.binary || after.binary,
		Before: FileFacts{Bytes: before.size, Executable: before.executable},
		After:  FileFacts{Bytes: after.size, Executable: after.executable},
	}
	switch {
	case !inBefore:
		diff.Change = FileAdded
	case !inAfter:
		diff.Change = FileRemoved
	case before.text == after.text && before.executable == after.executable:
		return FileDiff{}, false
	default:
		diff.Change = FileModified
	}
	if !diff.Binary && before.text != after.text {
		ops, cut := lineOps(before.text, after.text)
		diff.Lines, diff.Truncated = keptLines(ops, cut)
		diff.Section = changeSection(file, ops, before.text, after.text)
	}
	return diff, true
}

func lineOps(before, after string) ([]DiffLine, bool) {
	left, right := splitDiffLines(before), splitDiffLines(after)
	head := commonPrefixLen(left, right)
	ops := sameLines(left[:head])
	left, right = left[head:], right[head:]
	tail := commonSuffixLen(left, right)
	middle, cut := middleLineDiff(left[:len(left)-tail], right[:len(right)-tail])
	ops = append(ops, middle...)
	ops = append(ops, sameLines(left[len(left)-tail:])...)
	return ops, cut
}

func keptLines(ops []DiffLine, cut bool) ([]DiffLine, bool) {
	kept := keepAroundChanges(ops)
	if len(kept) > maxDiffLines {
		return kept[:maxDiffLines], true
	}
	return kept, cut
}

func changeSection(file string, ops []DiffLine, before, after string) string {
	if path.Ext(file) != ".md" {
		return ""
	}
	beforeAt, afterAt := 0, 0
	for _, op := range ops {
		switch op.Change {
		case LineSame:
			beforeAt++
			afterAt++
		case LineRemoved:
			return sectionAt(before, beforeAt)
		case LineAdded:
			return sectionAt(after, afterAt)
		}
	}
	return ""
}

func sectionAt(text string, index int) string {
	return markdownSections(splitDiffLines(text))[index]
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

func sameLines(lines []string) []DiffLine {
	ops := make([]DiffLine, 0, len(lines))
	for _, line := range lines {
		ops = append(ops, DiffLine{Change: LineSame, Text: line})
	}
	return ops
}

func middleLineDiff(left, right []string) ([]DiffLine, bool) {
	if len(left)*len(right) > maxDiffCells {
		return nil, true
	}
	common := commonLines(left, right)
	var lines []DiffLine
	leftAt, rightAt := 0, 0
	for leftAt < len(left) || rightAt < len(right) {
		switch {
		case leftAt < len(left) && rightAt < len(right) && left[leftAt] == right[rightAt]:
			lines = append(lines, DiffLine{Change: LineSame, Text: left[leftAt]})
			leftAt++
			rightAt++
		case rightAt < len(right) && (leftAt == len(left) || common[leftAt][rightAt+1] >= common[leftAt+1][rightAt]):
			lines = append(lines, DiffLine{Change: LineAdded, Text: right[rightAt]})
			rightAt++
		default:
			lines = append(lines, DiffLine{Change: LineRemoved, Text: left[leftAt]})
			leftAt++
		}
	}
	return lines, false
}

func keepAroundChanges(ops []DiffLine) []DiffLine {
	kept := make([]bool, len(ops))
	for index := range ops {
		if ops[index].Change == LineSame {
			continue
		}
		for near := max(0, index-diffContext); near <= min(len(ops)-1, index+diffContext); near++ {
			kept[near] = true
		}
	}
	var out []DiffLine
	for index := range ops {
		switch {
		case kept[index]:
			out = append(out, ops[index])
		case index == 0 || kept[index-1]:
			out = append(out, DiffLine{Change: LineSkipped})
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

func diffTrees(current, proposed fs.FS) ([]FileDiff, error) {
	before, err := fileSnapshotsOf(current)
	if err != nil {
		return nil, err
	}
	after, err := fileSnapshotsOf(proposed)
	if err != nil {
		return nil, err
	}
	names := make(map[string]bool, len(before)+len(after))
	for file := range before {
		names[file] = true
	}
	for file := range after {
		names[file] = true
	}
	var diffs []FileDiff
	for _, file := range slices.Sorted(maps.Keys(names)) {
		beforeFile, inBefore := before[file]
		afterFile, inAfter := after[file]
		if diff, changed := diffFile(file, beforeFile, afterFile, inBefore, inAfter); changed {
			diffs = append(diffs, diff)
		}
	}
	return diffs, nil
}
