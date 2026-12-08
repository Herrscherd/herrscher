package usage

import (
	"cmp"
	"slices"
	"sort"

	"github.com/Herrscherd/herrscher/core/contextwindow"
)

// FitToolOutputs keeps the heaviest tools of one turn, by tokens, as many as the record still fits one ledger line with, and returns them in the order they ran.
func FitToolOutputs(record Record, outputs []contextwindow.ToolOutput) []contextwindow.ToolOutput {
	ranked := slices.Clone(outputs)
	slices.SortStableFunc(ranked, func(left, right contextwindow.ToolOutput) int {
		return cmp.Compare(right.Tokens, left.Tokens)
	})
	fits := func(count int) bool {
		record.ToolOutputs = ranked[:count]
		_, err := encodeLine(record)
		return err == nil
	}
	kept := max(sort.Search(len(ranked)+1, func(count int) bool { return !fits(count) })-1, 0)
	fitting := ranked[:kept]
	return slices.DeleteFunc(slices.Clone(outputs), func(output contextwindow.ToolOutput) bool {
		return !slices.Contains(fitting, output)
	})
}
