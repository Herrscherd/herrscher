package bridge

import (
	"context"

	"github.com/Herrscherd/herrscher-contracts/memory"
)

type skillUser interface {
	SkillUsed(ctx context.Context, names []string)
}

func reportSkillUse(ctx context.Context, orch memory.Orchestrator, names []string) {
	if len(names) == 0 {
		return
	}
	if u, ok := orch.(skillUser); ok {
		u.SkillUsed(ctx, names)
	}
}
