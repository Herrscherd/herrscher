package main

import (
	"fmt"
	"strings"
	"time"
)

const (
	turnTimeout  = 10 * time.Minute
	pollInterval = 2 * time.Second
	filePerm     = 0o600
	dirPerm      = 0o700
	percent      = 100
)

type taskResult struct {
	Mode       string       `json:"mode"`
	Task       string       `json:"task"`
	Session    string       `json:"session"`
	Turns      []turnRecord `json:"turns"`
	Mismatches []mismatch   `json:"mismatches,omitempty"`
	Success    bool         `json:"success"`
	CostUSD    float64      `json:"costUsd"`
}

type modeSummary struct {
	Mode         string  `json:"mode"`
	Tasks        int     `json:"tasks"`
	Successes    int     `json:"successes"`
	Turns        int     `json:"turns"`
	InputPerTurn float64 `json:"inputPerTurn"`
	CacheRate    float64 `json:"cacheRate"`
	CostPerTask  float64 `json:"costPerTask"`
	TotalCostUSD float64 `json:"totalCostUsd"`
}

type report struct {
	RunID      string        `json:"runId"`
	Model      string        `json:"model"`
	BackendCLI string        `json:"backendCli"`
	Herrscher  string        `json:"herrscher"`
	Modes      []modeSummary `json:"modes"`
	Tasks      []taskResult  `json:"tasks"`
	SpendUSD   float64       `json:"spendUsd"`
}

func summarize(results []taskResult) []modeSummary {
	var order []string
	byMode := make(map[string]*modeSummary)
	inputs := make(map[string]int64)
	cached := make(map[string]int64)
	for _, result := range results {
		summary, ok := byMode[result.Mode]
		if !ok {
			summary = &modeSummary{Mode: result.Mode}
			byMode[result.Mode] = summary
			order = append(order, result.Mode)
		}
		summary.Tasks++
		if result.Success {
			summary.Successes++
		}
		summary.TotalCostUSD += result.CostUSD
		for _, turn := range result.Turns {
			summary.Turns++
			inputs[result.Mode] += turn.input()
			cached[result.Mode] += turn.CacheRead
		}
	}
	out := make([]modeSummary, 0, len(order))
	for _, name := range order {
		summary := byMode[name]
		if summary.Turns > 0 {
			summary.InputPerTurn = float64(inputs[name]) / float64(summary.Turns)
		}
		if inputs[name] > 0 {
			summary.CacheRate = float64(cached[name]) / float64(inputs[name])
		}
		if summary.Tasks > 0 {
			summary.CostPerTask = summary.TotalCostUSD / float64(summary.Tasks)
		}
		out = append(out, *summary)
	}
	return out
}

func renderTable(rep report, tran *translator) (string, error) {
	var builder strings.Builder
	header := func(keys ...msgKey) {
		cells := make([]string, 0, len(keys))
		rule := make([]string, 0, len(keys))
		for _, key := range keys {
			cells = append(cells, tran.Text(key, nil))
			rule = append(rule, "---")
		}
		builder.WriteString("| " + strings.Join(cells, " | ") + " |\n")
		builder.WriteString("|" + strings.Join(rule, "|") + "|\n")
	}
	header(msgTableMode, msgTableTasksOK, msgTableTurns, msgTableInputTurn, msgTableCacheRate, msgTableCostTask, msgTableTotal)
	for _, row := range rep.Modes {
		fmt.Fprintf(&builder, "| %s | %d/%d | %d | %.0f | %.1f%% | %.4f | %.4f |\n",
			row.Mode, row.Successes, row.Tasks, row.Turns, row.InputPerTurn, row.CacheRate*percent, row.CostPerTask, row.TotalCostUSD)
	}
	builder.WriteString("\n")
	header(msgTableMode, msgTableTask, msgTableSuccess, msgTableSession, msgTableCost, msgTableMismatches)
	for _, row := range rep.Tasks {
		fmt.Fprintf(&builder, "| %s | %s | %s | %s | %.4f | %s |\n",
			row.Mode, row.Task, yesNo(tran, row.Success), row.Session, row.CostUSD, mismatchCell(tran, row.Mismatches))
	}
	return builder.String(), tran.Err()
}

func yesNo(tran *translator, value bool) string {
	if value {
		return tran.Text(msgYes, nil)
	}
	return tran.Text(msgNo, nil)
}

func mismatchCell(tran *translator, mismatches []mismatch) string {
	texts := make([]string, 0, len(mismatches))
	for _, m := range mismatches {
		texts = append(texts, mismatchText(tran, m))
	}
	return strings.Join(texts, "; ")
}

func mismatchText(tran *translator, item mismatch) string {
	switch item.Kind {
	case kindStillExists:
		return tran.Text(msgMismatchAbsent, params{paramFile: item.File})
	case kindMissing:
		return tran.Text(msgMismatchMissing, params{paramFile: item.File})
	case kindContent:
		return tran.Text(msgMismatchContent, params{paramFile: item.File, paramContent: item.Content})
	}
	return string(item.Kind)
}

func newRunID(now time.Time) string {
	return now.UTC().Format("20060102150405")
}
