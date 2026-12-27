package forgecmd

import (
	"context"
	"errors"
	"log/slog"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
)

// Retirements deletes the branches of the sessions that close once their pull request merged, and tells what became of
// them. Wanted tells whether the branches of a session are to be deleted then, and Language is the one of a caller that
// states none.
type Retirements struct {
	Messages *clitext.Messages
	Desk     *sessionforge.Desk
	Language func() i18n.Language
	Wanted   func(session string) bool
	Log      *slog.Logger
}

// Plan looks at the branches of session while its work directory still exists. The function it returns deletes them once
// the directory is gone and tells the caller what happened, or answers nothing when nothing was to be deleted.
func (r Retirements) Plan(ctx context.Context, session string) func(context.Context) string {
	if !r.Wanted(session) {
		return nothingRetired
	}
	retirement, err := r.Desk.PlanRetirement(ctx, session)
	if errors.Is(err, sessionforge.ErrNothingToRetire) {
		return nothingRetired
	}
	return func(ctx context.Context) string {
		text, unsaid := r.outcome(ctx, session, retirement, err)
		if unsaid != nil {
			r.Log.WarnContext(ctx, "branches of the closed session not reported", "session", session, "err", unsaid)
			return ""
		}
		return text
	}
}

func (r Retirements) outcome(ctx context.Context, session string, planned *sessionforge.Retirement, refusal error) (string, error) {
	lang := clitext.CallerLanguage(ctx, r.Language)
	if refusal != nil {
		return retirementRefused(r.Messages, lang, session, refusal)
	}
	return retiredText(r.Messages, lang, planned.Run(ctx))
}

func nothingRetired(context.Context) string {
	return ""
}
