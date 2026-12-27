package host

import (
	"context"
	"errors"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/connectors/connectorcmd"
	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/operatorpost"
	"github.com/Herrscherd/herrscher/core/internal/settings"
)

const (
	verbEnvSet    = "env set"
	verbEnvUnset  = "env unset"
	verbSetBudget = "session set-budget"
)

func (h *hub) guardSessionCall(ctx context.Context, session string, path []string, input contracts.Input, args []string) error {
	if guarded, err := h.connectors.Guard(ctx, session, path, input, args); guarded {
		if refused, proposeOnly := errors.AsType[*connectorcmd.ProposeOnlyError](err); proposeOnly {
			return admission.Denied(refused.Reason)
		}
		return err
	}
	switch strings.Join(path, " ") {
	case verbEnvSet, verbEnvUnset:
		if err := settings.CheckSessionWrites(input.Get(paramKey)); err != nil {
			return admission.Denied(err.Error())
		}
	case verbSetBudget:
		return withinParentBudget(h.budget, session, input)
	}
	return nil
}

const announcedSubjectRunes = 240

func clippedSubject(subject string) string {
	runes := []rune(subject)
	if len(runes) <= announcedSubjectRunes {
		return subject
	}
	return string(runes[:announcedSubjectRunes]) + "…"
}

func (h *hub) operatorChannel() operatorChannel {
	return operatorChannel{
		reaches: func(session string) bool { return h.sessions != nil && h.sessions.reachesOperator(session) },
		post: func(ctx context.Context, session string, notice contracts.Notice, ledger *operatorpost.Ledger) (func(context.Context) bool, bool, error) {
			if h.sessions == nil {
				return func(context.Context) bool { return true }, false, nil
			}
			return h.sessions.postToOperator(ctx, session, notice, operatorpost.Wait{}, ledger)
		},
		language: func(session string) i18n.Language { return h.sessionLanguageSource(session)() },
		tell: func(ctx context.Context, session string, notice contracts.Notice) {
			if h.sessions != nil {
				h.sessions.Tell(ctx, session, notice)
			}
		},
	}
}

func (h *hub) announce(session string, notice contracts.Notice) {
	h.sessions.notices.Announce(session, notice)
}
