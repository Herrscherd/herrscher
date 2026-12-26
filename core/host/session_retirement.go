package host

import (
	"context"
	"errors"
	"log/slog"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/forgecmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/worktreerules"
)

func sessionRetirement(desk *sessionforge.Desk, store *state.State, messages *clitext.Messages, lang languageSource) manager.RetirementPlanner {
	return func(ctx context.Context, session string) func(context.Context) string {
		if store.SessionWorktreeRules(session).AfterMergeRule() != worktreerules.AfterMergeDelete {
			return nil
		}
		sess, ok := store.FindSession(session)
		if !ok || sess.Host != "" || sess.Worktree == "" || sess.Scratch {
			return nil
		}
		retirement, err := desk.PlanRetirement(ctx, session)
		if errors.Is(err, sessionforge.ErrNothingToRetire) {
			return nil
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

func retirementText(text string, err error) string {
	if err != nil {
		slog.Warn("branches of the closed session not reported", "err", err)
		return ""
	}
	return text
}
