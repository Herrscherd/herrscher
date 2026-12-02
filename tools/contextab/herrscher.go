package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
)

type commander interface {
	run(ctx context.Context, args ...string) ([]byte, error)
}

type herrscherCLI struct {
	bin      string
	root     string
	state    string
	instance string
}

func (c herrscherCLI) run(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, c.bin, args...)
	cmd.Dir = c.root
	cmd.Env = append(os.Environ(), "HERRSCHER_STATE_DIR="+c.state, "HERRSCHER_INSTANCE_ID="+c.instance)
	out, err := cmd.Output()
	if err != nil {
		return out, messageError{key: msgErrCommand, params: params{paramCommand: strings.Join(args, " ")}, cause: err}
	}
	return out, nil
}

type turnRecord struct {
	TokensIn    int64   `json:"tokens_in"`
	CacheRead   int64   `json:"cache_read"`
	CacheCreate int64   `json:"cache_create"`
	Cost        float64 `json:"cost"`
}

func (t turnRecord) input() int64 {
	return t.TokensIn + t.CacheRead + t.CacheCreate
}

type sessionInfo struct {
	Name string `json:"Name"`
	Dir  string `json:"Dir"`
}

type usageReport struct {
	Spend struct {
		SessionRows []struct {
			Session string  `json:"session"`
			Cost    float64 `json:"cost"`
		} `json:"sessionRows"`
	} `json:"spend"`
}

func parseHistory(raw []byte) ([]turnRecord, error) {
	var turns []turnRecord
	if err := json.Unmarshal(raw, &turns); err != nil {
		return nil, messageError{key: msgErrHistory, cause: err}
	}
	return turns, nil
}

func parseSessionInfo(raw []byte, name string) (sessionInfo, error) {
	var sessions []sessionInfo
	if err := json.Unmarshal(raw, &sessions); err != nil {
		return sessionInfo{}, messageError{key: msgErrSessionInfo, cause: err}
	}
	for _, candidate := range sessions {
		if candidate.Name == name {
			return candidate, nil
		}
	}
	return sessionInfo{}, messageError{key: msgErrNoSession, params: params{paramName: name}}
}

func parseUsageCosts(raw []byte) (map[string]float64, error) {
	var rep usageReport
	if err := json.Unmarshal(raw, &rep); err != nil {
		return nil, messageError{key: msgErrUsageReport, cause: err}
	}
	costs := make(map[string]float64, len(rep.Spend.SessionRows))
	for _, row := range rep.Spend.SessionRows {
		costs[row.Session] = row.Cost
	}
	return costs, nil
}
