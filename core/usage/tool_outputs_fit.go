package usage

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/Herrscherd/herrscher/core/contextwindow"
)

// FitToolOutputs keeps the heaviest tools of one turn, by tokens, each one that the record still fits one ledger line with, and returns them in the order they ran.
func FitToolOutputs(record Record, outputs []contextwindow.ToolOutput) ([]contextwindow.ToolOutput, error) {
	record.ToolOutputs = nil
	base, err := marshaledLen(record)
	if err != nil {
		return nil, err
	}
	frame, err := toolOutputsFrame(record, base)
	if err != nil {
		return nil, err
	}
	order := make([]int, len(outputs))
	for index := range order {
		order[index] = index
	}
	slices.SortStableFunc(order, func(left, right int) int {
		return cmp.Compare(outputs[right].Tokens, outputs[left].Tokens)
	})
	kept := make([]bool, len(outputs))
	used := base
	listed := false
	for _, index := range order {
		size, err := toolOutputLen(outputs[index])
		if err != nil {
			return nil, err
		}
		cost := size + 1
		if !listed {
			cost += frame
		}
		if used+cost >= maxLedgerLine {
			continue
		}
		used += cost
		listed = true
		kept[index] = true
	}
	fitting := make([]contextwindow.ToolOutput, 0, len(outputs))
	for index := range outputs {
		if kept[index] {
			fitting = append(fitting, outputs[index])
		}
	}
	return fitting, nil
}

func toolOutputsFrame(record Record, base int) (int, error) {
	probe := record
	probe.ToolOutputs = []contextwindow.ToolOutput{{}}
	withProbe, err := marshaledLen(probe)
	if err != nil {
		return 0, err
	}
	empty, err := toolOutputLen(contextwindow.ToolOutput{})
	if err != nil {
		return 0, err
	}
	return withProbe - base - empty - 1, nil
}

func toolOutputLen(output contextwindow.ToolOutput) (int, error) {
	return marshaledLen(output)
}

func marshaledLen(value any) (int, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return 0, fmt.Errorf("usage tool outputs: %w", err)
	}
	return len(encoded), nil
}
