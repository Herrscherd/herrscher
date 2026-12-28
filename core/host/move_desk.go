package host

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/errortext"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove/movecmd"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove/relocation"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/hostview"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
	"github.com/Herrscherd/herrscher/core/localized"
)

type moveAssembly struct {
	messages   *clitext.Messages
	lang       languageSource
	store      *state.State
	sessions   *sessionTable
	supervisor sessionstore.Restarter
	placer     hostview.Placer
	accounts   hostview.AccountsReader
	partDir    string
	approvals  *approvaldesk.Desk
}

func newSessionMover(lifetime context.Context, assembly moveAssembly) *relocation.Mover {
	seat := sessionstore.Moving{
		Store:     assembly.store,
		Restarter: assembly.supervisor,
		PartDir:   assembly.partDir,
		Claim:     assembly.sessions.ClaimIdle,
		Courier:   courierOf(assembly.sessions),
	}
	return relocation.New(lifetime, relocation.Needs{
		Sessions:    seat,
		Hosts:       hostview.Moves{Placer: assembly.placer, Accounts: assembly.accounts},
		Turns:       assembly.sessions,
		CheckWriter: seat.CheckWriter,
		PostponedFailed: func(ctx context.Context, request relocation.Request, cause error) {
			assembly.tellPostponed(ctx, seat.Courier, request, cause)
		},
		ApprovalPending: awaitingApproval(assembly.approvals),
		Uncommitted:     sessionmove.ReadUncommitted,
	})
}

func sessionMoveCmd(name func(string) contracts.Name, messages *clitext.Messages, lang languageSource, store *state.State, mover movecmd.Mover) contracts.LeafNode {
	return movecmd.Leaf(name, movecmd.Needs{
		Messages:  messages,
		Mover:     mover,
		Language:  languageOfSessions(store, lang),
		LocalHost: fleet.Local,
		Explain: func(lang i18n.Language, refusal error) error {
			return errortext.Localize(messages, lang, refusal)
		},
	})
}

func awaitingApproval(desk *approvaldesk.Desk) func(session string) bool {
	return func(session string) bool {
		if desk == nil {
			return false
		}
		waiting := desk.Waiting()
		for index := range waiting {
			if waiting[index].Session == session {
				return true
			}
		}
		return false
	}
}

func (a moveAssembly) tellPostponed(ctx context.Context, courier lifecycle.Courier, request relocation.Request, cause error) {
	host := hostLabel(request.Host)
	lang := i18n.Resolve(languageOfSessions(a.store, a.lang)(request.Session))
	a.store.Log().Warn("session move deferred to the end of its turn failed", "session", request.Session, "host", host, "err", cause)
	reason := localized.CauseError(errortext.Localize(a.messages, lang, cause).Error())
	notice := a.messages.CausedText(lang, reason, clitext.SessionMoveDeferredFailed, clitext.Params{
		clitext.ParamName: request.Session,
		clitext.ParamHost: host,
	})
	if !courier.Deliver(ctx, request.Session, notice) {
		a.store.Log().Warn("session move notice not delivered", "session", request.Session)
	}
}

func hostLabel(host string) string {
	if host == "" {
		return fleet.Local
	}
	return host
}
