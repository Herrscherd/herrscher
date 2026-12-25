// Package consent asks whether an agent may do what it is about to do, on every path that leads to the approval desk.
package consent

import (
	"context"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalview"
)

const (
	// BridgeBound is the longest the desk may take for a call that the bridge waits for.
	BridgeBound = approval.BridgeAnswerWait - approval.DeskMargin
	// HookBound is the longest the desk may take for a call that an approval hook waits for.
	HookBound = approval.HookAnswerWait - approval.DeskMargin
)

// Posture is what a session is allowed to do, and who answers for it. Wait is how long that person has.
type Posture struct {
	Policy approval.Policy
	Mode   approval.Mode
	Person string
	Wait   time.Duration
}

// Needs is what a broker works with. Language is the language that refusals are written in.
type Needs struct {
	Messages  *clitext.Messages
	Language  func() i18n.Language
	Desk      *approvaldesk.Desk
	PostureOf func(session string) Posture
}

// Broker puts the calls of the sessions to the desk.
type Broker struct {
	needs Needs
}

// New returns a broker.
func New(needs Needs) *Broker {
	return &Broker{needs: needs}
}

// Decide decides a call that waits as long as the operator lets it. The text is the reason of a refusal.
func (b *Broker) Decide(ctx context.Context, session string, request approval.Request) (approval.Decision, string) {
	return b.explained(ctx, b.question(session, request))
}

// DecideWithin decides a call that can not wait longer than bound. The text is the reason of a refusal.
func (b *Broker) DecideWithin(ctx context.Context, bound time.Duration, session string, request approval.Request) (approval.Decision, string) {
	bounded, cancel := context.WithTimeout(ctx, bound)
	defer cancel()
	question := b.question(session, request)
	question.Bound = bound
	return b.explained(bounded, question)
}

func (b *Broker) explained(ctx context.Context, question approvaldesk.Question) (approval.Decision, string) {
	decision, denial := b.needs.Desk.Decide(ctx, question)
	if decision == approval.Allow {
		return decision, ""
	}
	return decision, b.DenialText(denial, approvalview.Describe(question.Request))
}

func (b *Broker) question(session string, request approval.Request) approvaldesk.Question {
	posture := b.needs.PostureOf(session)
	request.Person = posture.Person
	return approvaldesk.Question{Session: session, Request: request, Policy: posture.Policy, Mode: posture.Mode, Wait: posture.Wait}
}

// DenialText tells an agent why the call it described was refused.
func (b *Broker) DenialText(denial approvaldesk.Denial, described string) string {
	return approvalview.DenialText(b.needs.Messages, b.needs.Language(), denial, described)
}

// DecideVerb decides a command of the daemon that an agent runs. The mode of the session does not count: a person answers for what no rule allows.
func (b *Broker) DecideVerb(ctx context.Context, session string, request approval.Request) (approval.Decision, approvaldesk.Denial) {
	bounded, cancel := context.WithTimeout(ctx, HookBound)
	defer cancel()
	question := b.question(session, request)
	question.Mode, question.Bound = approval.ModeStrict, HookBound
	return b.needs.Desk.Decide(bounded, question)
}

// AllowsTracked reports whether a session may write rel, a tracked file that names its MCP servers. Without ask, only a rule can allow it.
func (b *Broker) AllowsTracked(ctx context.Context, session, rel string, ask bool) bool {
	subject := "mcp write " + rel
	request := approval.Request{Tool: approval.VerbTool, Subject: subject, Shown: subject}
	if !ask {
		question := b.question(session, request)
		decision, _ := question.Policy.Decide(question.Request)
		return decision == approval.Allow
	}
	decision, _ := b.DecideVerb(ctx, session, request)
	return decision == approval.Allow
}

// Asker answers the requests that a backend of session sends, each within bound.
func (b *Broker) Asker(session string, bound time.Duration) contracts.ApprovalAsker {
	return func(ctx context.Context, asked contracts.ApprovalRequest) contracts.ApprovalAnswer {
		decision, reason := b.DecideWithin(ctx, bound, session, approval.Request{Tool: strings.TrimSpace(asked.Tool), Subject: asked.Subject})
		if decision == approval.Allow {
			return contracts.ApprovalAnswer{ID: asked.ID, Decision: contracts.DecisionAllow}
		}
		return contracts.ApprovalAnswer{ID: asked.ID, Decision: contracts.DecisionDeny, Reason: reason}
	}
}
