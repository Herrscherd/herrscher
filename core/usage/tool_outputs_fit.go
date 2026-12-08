package usage

import (
	"cmp"
	"encoding/json"
	"slices"

	"github.com/Herrscherd/herrscher/core/contextwindow"
)

const toolOutputsFrame = len(`,"toolOutputs":[`)

// FitToolOutputs keeps the heaviest tools of one turn, by tokens, each one that the record still fits one ledger line with, and returns them in the order they ran.
func FitToolOutputs(record Record, outputs []contextwindow.ToolOutput) []contextwindow.ToolOutput {
	record.ToolOutputs = nil
	base, err := encodeLine(record)
	if err != nil {
		return nil
	}
	order := make([]int, len(outputs))
	for index := range order {
		order[index] = index
	}
	slices.SortStableFunc(order, func(left, right int) int {
		return cmp.Compare(outputs[right].Tokens, outputs[left].Tokens)
	})
	kept := make([]bool, len(outputs))
	used := 0
	for _, index := range order {
		size, err := json.Marshal(outputs[index])
		if err != nil {
			continue
		}
		cost := len(size) + 1
		if used == 0 {
			cost += toolOutputsFrame
		}
		if len(base)+used+cost > maxLedgerLine-1 {
			continue
		}
		used += cost
		kept[index] = true
	}
	fitting := make([]contextwindow.ToolOutput, 0, len(outputs))
	for index := range outputs {
		if kept[index] {
			fitting = append(fitting, outputs[index])
		}
	}
	return fitting
}
