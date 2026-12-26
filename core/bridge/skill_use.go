package bridge

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

type skillUser interface {
	SkillUsed(ctx context.Context, names []string)
}

func reportSkillUse(ctx context.Context, orch contracts.Orchestrator, names []string) {
	if len(names) == 0 {
		return
	}
	if u, ok := orch.(skillUser); ok {
		u.SkillUsed(ctx, names)
	}
}
