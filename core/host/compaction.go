package host

import (
	"context"
	"os"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/compaction"
)

func (options Options) compactionPolicy(ctx context.Context, messages *clitext.Messages) (*compaction.Policy, error) {
	return compaction.NewPolicy(ctx, compaction.Settings{
		Messages:      messages,
		Percent:       options.CompactPercent,
		Stack:         options.CompactStack,
		ContextLimits: options.ContextLimits,
		Backends:      contracts.Default.Backends(),
		Compactors:    contracts.Default.Compactors(),
		Getenv:        os.Getenv,
		Warn: func(cause error, key clitext.Key, params map[string]any) {
			warnLiveCaused(messages, options.Warnings, options.languageSource(), cause, key, params)
		},
	})
}

func neverCompacted() int {
	return 0
}

func (t *sessionTable) compactionOf(name string) (*compaction.Policy, func() int) {
	if t == nil {
		return &compaction.Policy{}, neverCompacted
	}
	return t.compaction, func() int { return t.percentOfSession(name) }
}
