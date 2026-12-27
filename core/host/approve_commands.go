package host

import (
	"context"
	"fmt"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/agent/provision"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvecmd"
	"github.com/Herrscherd/herrscher/core/internal/approval/consent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/accessview"
	"github.com/Herrscherd/herrscher/core/internal/state/postureview"
	"github.com/Herrscherd/herrscher/core/scope"
)

type hookWriter func(ctx context.Context, session string) string

func mountApproveFamily(reg *cli.Registry, messages *clitext.Messages, lang languageSource, hostState *state.State, approvals *approvaldesk.Desk, asked *consent.Broker, sessions *sessionTable, access *connection.Access, hook hookWriter) error {
	return approvecmd.Mount(reg, approvecmd.Needs{
		Messages:  messages,
		Language:  lang,
		Desk:      approvals,
		Rules:     ruleBookOf(hostState),
		Tree:      reg.Index(),
		Settings:  hostState,
		Questions: accessQuestions{store: hostState, access: access},
		Sessions:  approvedSessions{store: hostState, gates: ungatedBackend, sessions: sessions, operator: lang, hook: hook},
		Answerer: func(ctx context.Context) approval.Answerer {
			return approval.Answerer{Holder: authz.HolderFrom(ctx), Person: accessview.Of(hostState).Acting(authz.PrincipalFrom(ctx))}
		},
		Ask: func(ctx context.Context, session string, request approval.Request) (approval.Decision, string) {
			return asked.DecideWithin(ctx, consent.HookBound, session, request)
		},
		RatesRisk:      newRiskRater(messages).Configured,
		LearnedSkills:  scope.LearnedSkillsVariable,
		UnknownSession: func(session string) error { return &roster.NotFoundError{Name: session} },
		Resume:         sessions.resumeParkedTurns,
		Now:            time.Now,
		Log:            hostState.Log(),
		AskBound:       consent.HookBound,
		ModeBound:      provision.OperationTimeout + provision.RefreshMargin,
	})
}

type accessQuestions struct {
	store  *state.State
	access *connection.Access
}

func (q accessQuestions) Asked(id string) bool {
	return q.access.Asked(id)
}

func (q accessQuestions) Answer(ctx context.Context, id string, reach approvaldesk.Scope) error {
	return answerAccessFromApprove(ctx, q.access, id, reach)
}

func (q accessQuestions) Pending(ctx context.Context, now time.Time) []approvecmd.Pending {
	return accessPending(ctx, q.store, q.access, now)
}

type approvedSessions struct {
	store    *state.State
	gates    approval.Gates
	sessions *sessionTable
	operator languageSource
	hook     hookWriter
}

func (s approvedSessions) Authenticated(session, token string) bool {
	return s.sessions.tokens.Matches(session, token)
}

func (s approvedSessions) Listed(ctx context.Context, session string) bool {
	return accessview.Of(s.store).Listed(ctx, session)
}

func (s approvedSessions) CheckReach(caller, session string) error {
	if accessview.Of(s.store).InSubtree(caller, session) {
		return nil
	}
	return &admission.DeniedError{Reason: fmt.Sprintf("herrscher: `approve rule` names session %q, and you are session %q. A session reaches itself and the sessions it delegated, nothing else.", session, caller)}
}

func (s approvedSessions) Language(session string) i18n.Language {
	return namedSessionLanguage(s.store, session, s.operator())
}

func (s approvedSessions) SetMode(session, mode string) error {
	return postureview.Modes{Store: s.store, Gates: s.gates}.SetSession(session, mode)
}

func (s approvedSessions) Refreshed(ctx context.Context, session string) string {
	if s.hook == nil {
		return ""
	}
	return s.hook(ctx, session)
}
