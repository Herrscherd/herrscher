package turnsummary

import (
	"context"
	"strconv"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/gitenv"
)

const readLimit = 2 * time.Second

// Read returns the summary of a turn that ran from started to ended in the worktree dir: the files it left changed and not committed, and whether the branch is clean with commits its upstream lacks. Fields the worktree cannot give stay unset.
func Read(ctx context.Context, dir string, started, ended time.Time) contracts.TurnSummary {
	duration := ended.Sub(started).Milliseconds()
	summary := contracts.TurnSummary{DurationMs: &duration}
	if dir == "" {
		return summary
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), readLimit)
	defer cancel()
	files, err := changedFiles(ctx, dir)
	if err != nil {
		return summary
	}
	summary.Files = &files
	summary.ReadyToPush = files == 0 && commitsAhead(ctx, dir) > 0
	return summary
}

func changedFiles(ctx context.Context, dir string) (int, error) {
	out, err := gitenv.CommandIn(ctx, dir, "--no-optional-locks", "status", "--porcelain=v1", "--untracked-files=all").Output()
	if err != nil {
		return 0, err
	}
	changed := 0
	for line := range strings.SplitSeq(string(out), "\n") {
		if line != "" {
			changed++
		}
	}
	return changed, nil
}

func commitsAhead(ctx context.Context, dir string) int {
	out, err := gitenv.CommandIn(ctx, dir, "rev-list", "--count", "@{upstream}..HEAD").Output()
	if err != nil {
		return 0
	}
	ahead, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil {
		return 0
	}
	return ahead
}
