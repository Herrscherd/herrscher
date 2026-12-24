package host

import (
	"context"
	"crypto/rand"
	"io"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func bridgeDeskBound() time.Duration {
	return BridgeApprovalWait() - state.DeskAnswerMargin
}

func hookDeskBound() time.Duration {
	return HookAnswerWait() - state.DeskAnswerMargin
}

func newApprovals(messages *clitext.Messages, lang languageSource, warn io.Writer, store *state.State, sessions *sessionTable, tree approval.Tree) *approvaldesk.Desk {
	return approvaldesk.New(approvalNeeds(messages, lang, warn, store, sessions, tree))
}

func approvalNeeds(messages *clitext.Messages, lang languageSource, warn io.Writer, store *state.State, sessions *sessionTable, tree approval.Tree) approvaldesk.Needs {
	return approvaldesk.Needs{
		Sessions:      approvalSessions{sessions: sessions},
		Rules:         ruleBookOf(store),
		Ledger:        store,
		Judge:         registryRiskJudge(messages),
		Tree:          tree,
		Hides:         hidesSubject,
		ReminderAfter: func() time.Duration { return store.Notifications().Remind },
		Report:        approvalTroubleReporter(messages, lang, warn),
		Now:           time.Now,
		NewID:         rand.Text,
	}
}

type approvalDesk struct {
	messages  *clitext.Messages
	lang      languageSource
	warn      io.Writer
	store     *state.State
	agents    *agent.Store
	approvals *approvaldesk.Desk
	sessions  *sessionTable
}

func newApprovalDesk(messages *clitext.Messages, lang languageSource, warn io.Writer, store *state.State, agents *agent.Store, approvals *approvaldesk.Desk, sessions *sessionTable) *approvalDesk {
	return &approvalDesk{messages: messages, lang: lang, warn: warn, store: store, agents: agents, approvals: approvals, sessions: sessions}
}

func (d *approvalDesk) decideWithin(ctx context.Context, bound time.Duration, session string, req approval.Request) (approval.Decision, string) {
	bounded, cancel := context.WithTimeout(ctx, bound)
	defer cancel()
	question := d.questionOf(session, req)
	question.Bound = bound
	return d.answered(bounded, question)
}

func (d *approvalDesk) decide(ctx context.Context, session string, req approval.Request) (approval.Decision, string) {
	return d.answered(ctx, d.questionOf(session, req))
}

func (d *approvalDesk) answered(ctx context.Context, question approvaldesk.Question) (approval.Decision, string) {
	decision, denial := d.approvals.Decide(ctx, question)
	if decision == approval.Allow {
		return approval.Allow, ""
	}
	return decision, d.denialText(denial, describeRequest(question.Request))
}

func (d *approvalDesk) questionOf(session string, req approval.Request) approvaldesk.Question {
	req.Person = d.store.PersonOfSession(session)
	policy, mode := sessionPolicy(d.messages, d.lang, d.warn, d.store, d.agents, session)
	return approvaldesk.Question{Session: session, Request: req, Policy: policy, Mode: mode, Wait: d.store.ApprovalWait()}
}

func (d *approvalDesk) denialText(denial approvaldesk.Denial, request string) string {
	return approvalDenialText(d.messages, d.lang, denial, request)
}

func (d *approvalDesk) decideVerb(ctx context.Context, session string, req approval.Request) (approval.Decision, approvaldesk.Denial) {
	bound := hookDeskBound()
	bounded, cancel := context.WithTimeout(ctx, bound)
	defer cancel()
	question := d.questionOf(session, req)
	question.Mode, question.Bound = approval.ModeStrict, bound
	return d.approvals.Decide(bounded, question)
}

func (d *approvalDesk) trackedConsent(ctx context.Context, session, rel string, ask bool) bool {
	subject := "mcp write " + rel
	req := approval.Request{Tool: approval.VerbTool, Subject: subject, Shown: subject}
	if !ask {
		return d.allowedWithoutAsking(session, req)
	}
	decision, _ := d.decideVerb(ctx, session, req)
	return decision == approval.Allow
}

func (d *approvalDesk) allowedWithoutAsking(session string, req approval.Request) bool {
	question := d.questionOf(session, req)
	decided, _ := question.Policy.Decide(question.Request)
	return decided == approval.Allow
}

type approvalConsumer int

const (
	bridgeConsumer approvalConsumer = iota + 1
	seedConsumer
	tokenConsumer
)

func consumerBound(consumer approvalConsumer) (time.Duration, bool) {
	switch consumer {
	case bridgeConsumer:
		return bridgeDeskBound(), true
	case seedConsumer, tokenConsumer:
		return hookDeskBound(), true
	}
	return 0, false
}

func (d *approvalDesk) askerFor(consumer approvalConsumer, session string) contracts.ApprovalAsker {
	bound, known := consumerBound(consumer)
	if !known {
		return func(_ context.Context, req contracts.ApprovalRequest) contracts.ApprovalAnswer {
			return contracts.ApprovalAnswer{ID: req.ID, Decision: contracts.DecisionDeny, Reason: d.unknownConsumerReason()}
		}
	}
	return d.askerWithin(session, bound)
}

func (d *approvalDesk) decideFor(ctx context.Context, consumer approvalConsumer, session string, req approval.Request) (approval.Decision, string) {
	bound, known := consumerBound(consumer)
	if !known {
		return approval.Deny, d.unknownConsumerReason()
	}
	return d.decideWithin(ctx, bound, session, req)
}

func (d *approvalDesk) unknownConsumerReason() string {
	return d.messages.For(d.lang()).Text(clitext.ApprovalUnknownConsumer, nil)
}

func (d *approvalDesk) askerWithin(session string, bound time.Duration) contracts.ApprovalAsker {
	return func(ctx context.Context, req contracts.ApprovalRequest) contracts.ApprovalAnswer {
		decision, reason := d.decideWithin(ctx, bound, session, approval.Request{Tool: strings.TrimSpace(req.Tool), Subject: req.Subject})
		answer := contracts.ApprovalAnswer{ID: req.ID, Decision: contracts.DecisionDeny, Reason: reason}
		if decision == approval.Allow {
			answer.Decision = contracts.DecisionAllow
		}
		return answer
	}
}
