package host

import (
	"context"
	"errors"
	"log/slog"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/forgecmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/worktreerules"
)

func sessionRetirement(desk *sessionforge.Desk, store *state.State, messages *clitext.Messages, lang languageSource) func(ctx context.Context, session string) func(context.Context) string {
	return func(ctx context.Context, session string) func(context.Context) string {
		if store.SessionWorktreeRules(session).AfterMergeRule() != worktreerules.AfterMergeDelete {
			return nothingRetired
		}
		sess, ok := store.FindSession(session)
		if !ok || sess.Host != "" || sess.Worktree == "" || sess.Scratch {
			return nothingRetired
		}
		retirement, err := desk.PlanRetirement(ctx, session)
		if errors.Is(err, sessionforge.ErrNothingToRetire) {
			return nothingRetired
		}
		if err != nil {
			return func(ctx context.Context) string {
				text, textErr := forgecmd.RetirementRefused(messages, clitext.CallerLanguage(ctx, lang), session, err)
				return retirementText(text, textErr)
			}
		}
		return func(ctx context.Context) string {
			text, textErr := forgecmd.RetiredText(messages, clitext.CallerLanguage(ctx, lang), retirement.Run(ctx))
			return retirementText(text, textErr)
		}
	}
}

func nothingRetired(context.Context) string {
	return ""
}

func retirementText(text string, err error) string {
	if err != nil {
		slog.Warn("branches of the closed session not reported", "err", err)
		return ""
	}
	return text
}
