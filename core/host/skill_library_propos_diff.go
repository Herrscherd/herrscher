package host

import "strings"

const (
	maxDiffCells = 1 << 20
	maxDiffLines = 400
	diffSame     = " "
	diffAdded    = "+"
	diffRemoved  = "-"
)

type proposalDiffLine struct {
	Op   string `json:"op"`
	Text string `json:"text"`
}

func proposalLineDiff(before, after string) ([]proposalDiffLine, bool) {
	left, right := splitDiffLines(before), splitDiffLines(after)
	if len(left)*len(right) > maxDiffCells {
		return nil, true
	}
	common := commonLines(left, right)
	lines := make([]proposalDiffLine, 0, len(left)+len(right))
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
	if len(lines) > maxDiffLines {
		return lines[:maxDiffLines], true
	}
	return lines, false
}

func splitDiffLines(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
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
