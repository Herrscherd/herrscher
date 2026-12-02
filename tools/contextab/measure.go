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
	Mismatches []string     `json:"mismatches,omitempty"`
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
	RunID     string        `json:"runId"`
	Model     string        `json:"model"`
	ClaudeCLI string        `json:"claudeCli"`
	Herrscher string        `json:"herrscher"`
	Modes     []modeSummary `json:"modes"`
	Tasks     []taskResult  `json:"tasks"`
	SpendUSD  float64       `json:"spendUsd"`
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

func renderTable(rep report) string {
	var builder strings.Builder
	builder.WriteString("| mode | tasks ok | turns | input tokens per turn | cache rate | cost per task (USD) | total (USD) |\n")
	builder.WriteString("|---|---|---|---|---|---|---|\n")
	for _, row := range rep.Modes {
		fmt.Fprintf(&builder, "| %s | %d/%d | %d | %.0f | %.1f%% | %.4f | %.4f |\n",
			row.Mode, row.Successes, row.Tasks, row.Turns, row.InputPerTurn, row.CacheRate*percent, row.CostPerTask, row.TotalCostUSD)
	}
	builder.WriteString("\n| mode | task | success | session | cost (USD) | mismatches |\n")
	builder.WriteString("|---|---|---|---|---|---|\n")
	for _, row := range rep.Tasks {
		fmt.Fprintf(&builder, "| %s | %s | %t | %s | %.4f | %s |\n",
			row.Mode, row.Task, row.Success, row.Session, row.CostUSD, strings.Join(row.Mismatches, "; "))
	}
	return builder.String()
}

func newRunID(now time.Time) string {
	return now.UTC().Format("20060102150405")
}
