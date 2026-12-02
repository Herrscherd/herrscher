package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// CommandError reports a herrscher call that failed, with the arguments it was given.
type CommandError struct {
	Args []string
	Err  error
}

func (e *CommandError) Error() string {
	return fmt.Sprintf("%s: %v", strings.Join(e.Args, " "), e.Err)
}

func (e *CommandError) Unwrap() error {
	return e.Err
}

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
		return out, &CommandError{Args: args, Err: err}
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
		return nil, fmt.Errorf("session history: %w", err)
	}
	return turns, nil
}

func parseSessionInfo(raw []byte, name string) (sessionInfo, error) {
	var sessions []sessionInfo
	if err := json.Unmarshal(raw, &sessions); err != nil {
		return sessionInfo{}, fmt.Errorf("session info: %w", err)
	}
	for _, candidate := range sessions {
		if candidate.Name == name {
			return candidate, nil
		}
	}
	return sessionInfo{}, fmt.Errorf("session info: %w: %q", ErrNoSession, name)
}

func parseUsageCosts(raw []byte) (map[string]float64, error) {
	var rep usageReport
	if err := json.Unmarshal(raw, &rep); err != nil {
		return nil, fmt.Errorf("usage: %w", err)
	}
	costs := make(map[string]float64, len(rep.Spend.SessionRows))
	for _, row := range rep.Spend.SessionRows {
		costs[row.Session] = row.Cost
	}
	return costs, nil
}

// ErrTurnTimeout reports a session turn that did not finish within the wait allowed to it.
var ErrTurnTimeout = errors.New("turn did not finish in time")

// ErrSpendCap reports a campaign whose spend passed the ceiling set with -max-usd.
var ErrSpendCap = errors.New("spend ceiling reached")

// ErrNoSession reports a session that herrscher does not list in its session info.
var ErrNoSession = errors.New("no such session")
