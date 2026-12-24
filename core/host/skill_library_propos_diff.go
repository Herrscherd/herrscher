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
	i, j := 0, 0
	for i < len(left) || j < len(right) {
		switch {
		case i < len(left) && j < len(right) && left[i] == right[j]:
			lines = append(lines, proposalDiffLine{Op: diffSame, Text: left[i]})
			i++
			j++
		case j < len(right) && (i == len(left) || common[i][j+1] >= common[i+1][j]):
			lines = append(lines, proposalDiffLine{Op: diffAdded, Text: right[j]})
			j++
		default:
			lines = append(lines, proposalDiffLine{Op: diffRemoved, Text: left[i]})
			i++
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
	for i := range table {
		table[i] = make([]int, len(right)+1)
	}
	for i := len(left) - 1; i >= 0; i-- {
		for j := len(right) - 1; j >= 0; j-- {
			if left[i] == right[j] {
				table[i][j] = table[i+1][j+1] + 1
			} else {
				table[i][j] = max(table[i+1][j], table[i][j+1])
			}
		}
	}
	return table
}
