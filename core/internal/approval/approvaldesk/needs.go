package approvaldesk

import (
	"context"
	"errors"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/approval"
)

// ErrNoJudge is what Needs.Judge returns when no model can rate a request.
var ErrNoJudge = errors.New("no model rates the risk of a request")

// Sessions is what the desk asks of the running sessions. Agree returns false when the session does not run. Audience never returns nil, even for a session that does not run.
type Sessions interface {
	Agreed(session string, request approval.Request) bool
	Agree(session string, request approval.Request) bool
	Risk(session string, request approval.Request) (approval.Risk, bool)
	RecordRisk(session string, request approval.Request, risk approval.Risk)
	Audience(session string) Audience
}

// Audience shows a request to the people who may answer it. Close tells them that it no longer waits.
type Audience interface {
	Show(ctx context.Context, waiting Waiting)
	Remind(ctx context.Context, id string)
	Close(id string, outcome Outcome)
}

// Rules keeps a rule that a person agreed to for every session.
type Rules interface {
	Agree(rule approval.Rule) error
}

// Ledger counts the requests that a person allowed.
type Ledger interface {
	RecordApproval(now time.Time, remote bool) error
}

// Needs is what a desk works with. Judge rates a request, or returns ErrNoJudge. Hides reports whether the subject of a request holds something that must not be shown. ReminderAfter is how long a request waits before a reminder, zero for none. Report receives what went wrong without changing the answer.
type Needs struct {
	Sessions      Sessions
	Rules         Rules
	Ledger        Ledger
	Judge         func(ctx context.Context, request approval.Request) (approval.Risk, error)
	Tree          approval.Tree
	Hides         func(request approval.Request) bool
	ReminderAfter func() time.Duration
	Report        func(trouble Trouble)
	Now           func() time.Time
	NewID         func() string
}

// Problem is what went wrong around a request.
type Problem uint8

const (
	// NoJudge is a request that no model could rate.
	NoJudge Problem = iota + 1
	// JudgeFailed is a model that failed to rate the request.
	JudgeFailed
	// WaitShortened is a wait longer than the caller can stand.
	WaitShortened
	// GrantNotCounted is an allowed request missing from the ledger.
	GrantNotCounted
	// SessionStopped is an answer for a session that no longer runs.
	SessionStopped
	// SubjectHidden is a request that no rule may name, because its subject is hidden.
	SubjectHidden
	// SubjectInexact is a request that no rule can name exactly.
	SubjectInexact
	// RuleNotKept is a rule that could not be stored.
	RuleNotKept
)

// Trouble is one problem to report. Request goes with every problem but WaitShortened and GrantNotCounted, Session with SessionStopped, Rule with RuleNotKept, Wait and Bound with WaitShortened, and Err with JudgeFailed, GrantNotCounted and RuleNotKept.
type Trouble struct {
	Problem Problem
	Request approval.Request
	Session string
	Rule    approval.Rule
	Wait    time.Duration
	Bound   time.Duration
	Err     error
}
