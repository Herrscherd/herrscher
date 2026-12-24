package host

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvecmd"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type hookWriter func(ctx context.Context, session string) string

func mountApproveFamily(reg *cli.Registry, messages *clitext.Messages, lang languageSource, warn io.Writer, hostState *state.State, agents *agent.Store, approvals *approvaldesk.Desk, sessions *sessionTable, access *connection.Access, hook hookWriter) error {
	desk := newApprovalDesk(messages, lang, warn, hostState, agents, approvals, sessions)
	return approvecmd.Mount(reg, approvecmd.Needs{
		Messages:  messages,
		Language:  lang,
		Desk:      approvals,
		Rules:     ruleBookOf(hostState),
		Tree:      reg.Index(),
		Settings:  hostState,
		Questions: accessQuestions{store: hostState, access: access},
		Sessions:  approvedSessions{store: hostState, sessions: sessions, operator: lang, hook: hook},
		Answerer: func(ctx context.Context) approval.Answerer {
			return approval.Answerer{Holder: callerHolder(ctx), Person: personOf(hostState, authz.PrincipalFrom(ctx))}
		},
		Ask: func(ctx context.Context, session string, request approval.Request) (approval.Decision, string) {
			return desk.decideFor(ctx, tokenConsumer, session, request)
		},
		RatesRisk:      riskModelConfigured,
		LearnedSkills:  learnedSkillsEnvironment,
		Shown:          func(request approval.Request) string { return clip(displayedSubject(request)) },
		UnknownSession: func(session string) error { return &NotFoundError{Kind: kindSession, Name: session} },
		Resume:         sessions.resumeParkedTurns,
		Now:            time.Now,
		Log:            hostState.Log(),
		AskBound:       hookDeskBound(),
		ModeBound:      manager.MCPOperationTimeout + manager.MCPRefreshMargin,
	})
}

type accessQuestions struct {
	store  *state.State
	access *connection.Access
}

func (q accessQuestions) Asked(id string) bool {
	return q.access.Asked(id)
}

func (q accessQuestions) Answer(ctx context.Context, id string, scope approvaldesk.Scope) error {
	return answerAccessFromApprove(ctx, q.access, id, scope)
}

func (q accessQuestions) Pending(ctx context.Context, now time.Time) []approvecmd.Pending {
	return accessPending(ctx, q.store, q.access, now)
}

type approvedSessions struct {
	store    *state.State
	sessions *sessionTable
	operator languageSource
	hook     hookWriter
}

func (s approvedSessions) Authenticated(session, token string) bool {
	return s.sessions.tokenMatches(session, token)
}

func (s approvedSessions) Listed(ctx context.Context, session string) bool {
	return listedForCaller(ctx, s.store, session)
}

func (s approvedSessions) CheckReach(caller, session string) error {
	if inSubtreeOf(s.store, caller, session) {
		return nil
	}
	return &accessDeniedError{Reason: fmt.Sprintf("herrscher: `approve rule` names session %q, and you are session %q. A session reaches itself and the sessions it delegated, nothing else.", session, caller)}
}

func (s approvedSessions) Language(session string) i18n.Language {
	return namedSessionLanguage(s.store, session, s.operator())
}

func (s approvedSessions) SetMode(session, mode string) error {
	if _, err := manager.CheckSessionMode(s.store, GateFor, session, mode); err != nil {
		return err
	}
	return s.store.SetSessionApprovals(session, mode)
}

func (s approvedSessions) Refreshed(ctx context.Context, session string) string {
	if s.hook == nil {
		return ""
	}
	return s.hook(ctx, session)
}
