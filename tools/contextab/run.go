package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher/core/gitenv"
)

type campaign struct {
	cli        commander
	root       string
	state      string
	backend    string
	backendCLI string
	model      string
	maxUSD     float64
	runID      string
	turnWait   time.Duration
	poll       time.Duration
	version    func(ctx context.Context, name string) (string, error)
}

func (c campaign) measure(ctx context.Context) (report, error) {
	herrscher, err := c.herrscherVersion(ctx)
	if err != nil {
		return report{}, err
	}
	backendVersion, err := c.backendVersion(ctx)
	if err != nil {
		return report{}, err
	}
	rep := report{RunID: c.runID, Model: c.model, BackendCLI: backendVersion, Herrscher: herrscher}
	for _, variant := range modes() {
		if modeErr := c.measureMode(ctx, variant, &rep); modeErr != nil {
			return report{}, modeErr
		}
	}
	costs, err := c.costs(ctx)
	if err != nil {
		return report{}, err
	}
	for index := range rep.Tasks {
		rep.Tasks[index].CostUSD = costs[rep.Tasks[index].Session]
	}
	rep.Modes = summarize(rep.Tasks)
	spend, err := c.spend(ctx)
	if err != nil {
		return report{}, err
	}
	rep.SpendUSD = spend
	return rep, nil
}

func (c campaign) measureMode(ctx context.Context, variant mode, rep *report) error {
	agent := agentName(c.runID, variant.name)
	if err := c.prepareAgent(ctx, agent, variant); err != nil {
		return err
	}
	for _, spec := range tasks() {
		result, err := c.runTask(ctx, variant, spec, agent)
		if err != nil {
			return err
		}
		rep.Tasks = append(rep.Tasks, result)
		if err := c.checkCeiling(ctx); err != nil {
			return err
		}
	}
	return nil
}

func (c campaign) checkCeiling(ctx context.Context) error {
	spend, err := c.spend(ctx)
	if err != nil {
		return err
	}
	if spend > c.maxUSD {
		return messageError{key: msgErrSpendCap, params: params{paramSpent: fmt.Sprintf("%.4f", spend), paramCeiling: fmt.Sprintf("%.2f", c.maxUSD)}}
	}
	return nil
}

func (c campaign) prepareAgent(ctx context.Context, agent string, variant mode) error {
	if _, err := c.cli.run(ctx, "agent", "create", "--name", agent, "--backend", c.backend); err != nil {
		return err
	}
	home := filepath.Join(c.state, "agents", agent)
	for file, content := range variant.files {
		if err := os.WriteFile(filepath.Join(home, file), []byte(content), filePerm); err != nil {
			return messageError{key: msgErrAgentSwitch, params: params{paramFile: file}, cause: err}
		}
	}
	return nil
}

func (c campaign) runTask(ctx context.Context, variant mode, spec task, agent string) (taskResult, error) {
	session := sessionName(c.runID, variant.name, spec.name)
	if err := initRepo(ctx, filepath.Join(c.root, session)); err != nil {
		return taskResult{}, err
	}
	if _, err := c.cli.run(ctx, "session", "create", "--name", session, "--project", session,
		"--backend", c.backend, "--model", c.model, "--agent", agent); err != nil {
		return taskResult{}, err
	}
	for index, prompt := range spec.turns {
		if err := c.checkCeiling(ctx); err != nil {
			return taskResult{}, err
		}
		if _, err := c.cli.run(ctx, "session", "send", "--name", session, "--text", prompt); err != nil {
			return taskResult{}, err
		}
		if err := c.waitForTurns(ctx, session, index+1); err != nil {
			return taskResult{}, err
		}
	}
	turns, err := c.history(ctx, session)
	if err != nil {
		return taskResult{}, err
	}
	info, err := c.sessionInfo(ctx, session)
	if err != nil {
		return taskResult{}, err
	}
	mismatches, err := checkExpectations(info.Dir, spec.want)
	if err != nil {
		return taskResult{}, err
	}
	return taskResult{
		Mode:       variant.name,
		Task:       spec.name,
		Session:    session,
		Turns:      turns,
		Mismatches: mismatches,
		Success:    len(mismatches) == 0,
	}, nil
}

func (c campaign) waitForTurns(parent context.Context, session string, want int) error {
	ctx, cancel := context.WithTimeout(parent, c.turnWait)
	defer cancel()
	ticker := time.NewTicker(c.poll)
	defer ticker.Stop()
	for {
		turns, err := c.history(ctx, session)
		if err != nil {
			if parent.Err() != nil {
				return messageError{key: msgErrInterrupted}
			}
			return err
		}
		if len(turns) >= want && turns[want-1].Cost > 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			if parent.Err() != nil {
				return messageError{key: msgErrInterrupted}
			}
			return messageError{key: msgErrTurnTimeout, params: params{paramSession: session, paramCount: len(turns)}}
		case <-ticker.C:
		}
	}
}

func (c campaign) sessionInfo(ctx context.Context, session string) (sessionInfo, error) {
	raw, err := c.cli.run(ctx, "session", "info")
	if err != nil {
		return sessionInfo{}, err
	}
	return parseSessionInfo(raw, session)
}

func (c campaign) history(ctx context.Context, session string) ([]turnRecord, error) {
	raw, err := c.cli.run(ctx, "session", "history", "--name", session, "--json")
	if err != nil {
		return nil, err
	}
	return parseHistory(raw)
}

func (c campaign) costs(ctx context.Context) (map[string]float64, error) {
	raw, err := c.cli.run(ctx, "usage", "--json")
	if err != nil {
		return nil, err
	}
	return parseUsageCosts(raw)
}

func (c campaign) spend(ctx context.Context) (float64, error) {
	costs, err := c.costs(ctx)
	if err != nil {
		return 0, err
	}
	var total float64
	for session, cost := range costs {
		if strings.HasPrefix(session, sessionPrefix(c.runID)) {
			total += cost
		}
	}
	return total, nil
}

func (c campaign) backendVersion(ctx context.Context) (string, error) {
	if c.backendCLI == "" {
		return "", nil
	}
	return c.version(ctx, c.backendCLI)
}

func (c campaign) herrscherVersion(ctx context.Context) (string, error) {
	raw, err := c.cli.run(ctx, "version")
	if err != nil {
		return "", messageError{key: msgErrVersion, params: params{paramName: "herrscher"}, cause: err}
	}
	return strings.TrimSpace(string(raw)), nil
}

func execVersion(ctx context.Context, name string) (string, error) {
	raw, err := exec.CommandContext(ctx, name, "--version").Output()
	if err != nil {
		return "", messageError{key: msgErrVersion, params: params{paramName: name}, cause: err}
	}
	return strings.TrimSpace(string(raw)), nil
}

func initRepo(ctx context.Context, dir string) error {
	if err := os.MkdirAll(dir, dirPerm); err != nil {
		return err
	}
	for _, args := range [][]string{
		{"init", "-q"},
		{"-c", "user.name=contextab", "-c", "user.email=contextab@example.invalid", "commit", "-q", "--allow-empty", "-m", "init"},
	} {
		if out, err := gitenv.Command(ctx, append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			return messageError{key: msgErrGit, params: params{paramCommand: args[0], paramOutput: strings.TrimSpace(string(out))}, cause: err}
		}
	}
	return nil
}

func agentName(runID, variant string) string {
	return "ctxab" + runID + variant
}

func sessionPrefix(runID string) string {
	return "ctxab-" + runID + "-"
}

func sessionName(runID, variant, taskName string) string {
	return sessionPrefix(runID) + variant + "-" + taskName
}
