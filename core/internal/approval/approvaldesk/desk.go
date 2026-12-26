package approvaldesk

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/approval"
)

const (
	maxPerSession = 8
	maxWaiting    = 40
)

// Waiting is a request that waits for a person.
type Waiting struct {
	ID       string
	Session  string
	Request  approval.Request
	Asked    time.Time
	Deadline time.Time
}

// Question is a tool call to decide. Wait is how long a person has to answer. Bound shortens it to what the caller can stand, and zero sets no bound.
type Question struct {
	Session string
	Request approval.Request
	Policy  approval.Policy
	Mode    approval.Mode
	Wait    time.Duration
	Bound   time.Duration
}

type place struct {
	Waiting

	answer chan Answer
}

// Desk decides tool calls, and holds the ones that wait for a person.
type Desk struct {
	needs   Needs
	mu      sync.Mutex
	waiting map[string]*place
}

// New returns an empty desk.
func New(needs Needs) *Desk {
	return &Desk{needs: needs, waiting: make(map[string]*place)}
}

// Decide returns whether the call runs, after a person answered when one must. A call that does not run comes with its denial.
func (d *Desk) Decide(ctx context.Context, question Question) (approval.Decision, Denial) {
	ruled, matched := question.Policy.Decide(question.Request)
	decided := approval.Apply(question.Mode, question.Request.Tool, ruled, matched)
	if decided == approval.Deny {
		return approval.Deny, deniedByRule(question.Mode)
	}
	if d.settled(ctx, question, decided, matched) == approval.Allow {
		return approval.Allow, Denial{}
	}
	return d.ask(ctx, question)
}

func (d *Desk) settled(ctx context.Context, question Question, decided approval.Decision, matched bool) approval.Decision {
	if approval.RequiresHuman(question.Request, d.needs.Tree) {
		return approval.Ask
	}
	if d.needs.Sessions.Agreed(question.Session, question.Request) {
		return approval.Allow
	}
	if approval.Judged(question.Mode, question.Request.Tool, decided, matched) {
		return d.rated(ctx, question.Session, question.Request, decided)
	}
	return decided
}

func (d *Desk) rated(ctx context.Context, session string, request approval.Request, unrated approval.Decision) approval.Decision {
	if risk, known := d.needs.Sessions.Risk(session, request); known {
		return risk.Decision()
	}
	risk, err := d.needs.Judge(ctx, request)
	if errors.Is(err, ErrNoJudge) {
		d.needs.Report(Trouble{Problem: NoJudge, Request: request})
		return unrated
	}
	if err != nil {
		d.needs.Report(Trouble{Problem: JudgeFailed, Request: request, Err: err})
		return unrated
	}
	d.needs.Sessions.RecordRisk(session, request, risk)
	return risk.Decision()
}

func (d *Desk) ask(ctx context.Context, question Question) (approval.Decision, Denial) {
	wait := question.Wait
	if question.Bound > 0 && wait > question.Bound {
		d.needs.Report(Trouble{Problem: WaitShortened, Wait: wait, Bound: question.Bound})
		wait = question.Bound
	}
	now := d.needs.Now()
	asked := &place{
		Waiting: Waiting{ID: d.needs.NewID(), Session: question.Session, Request: question.Request, Asked: now, Deadline: now.Add(wait)},
		answer:  make(chan Answer, 1),
	}
	if refused := d.seat(asked); refused != (Denial{}) {
		return approval.Deny, refused
	}
	defer d.leave(asked)
	audience := d.needs.Sessions.Audience(question.Session)
	showing, cancel := context.WithTimeout(ctx, wait)
	audience.Show(showing, asked.Waiting)
	cancel()

	answer, unanswered := d.await(ctx, asked, wait, audience)
	if last, answered := d.leave(asked); answered {
		answer, unanswered = last, 0
	}
	if unanswered != 0 {
		audience.Close(asked.ID, unanswered)
		return approval.Deny, denialOf(unanswered, wait)
	}
	if answer.Decision() != approval.Allow {
		audience.Close(asked.ID, Denied)
		return approval.Deny, Denial{Cause: ByPerson, Reason: answer.Reason}
	}
	audience.Close(asked.ID, Allowed)
	d.keep(asked.Waiting, answer.Scope)
	return approval.Allow, Denial{}
}

func denialOf(unanswered Outcome, wait time.Duration) Denial {
	if unanswered == Expired {
		return Denial{Cause: ByTimeout, Wait: wait}
	}
	return Denial{Cause: ByEndOfTurn}
}

func (d *Desk) await(ctx context.Context, asked *place, wait time.Duration, audience Audience) (Answer, Outcome) {
	expiry := time.NewTimer(wait)
	defer expiry.Stop()
	var reminder <-chan time.Time
	if after := d.needs.ReminderAfter(); after > 0 {
		timer := time.NewTimer(after)
		defer timer.Stop()
		reminder = timer.C
	}
	for {
		select {
		case answer := <-asked.answer:
			return answer, 0
		case <-reminder:
			reminder = nil
			select {
			case answer := <-asked.answer:
				return answer, 0
			default:
			}
			audience.Remind(ctx, asked.ID)
		case <-expiry.C:
			return Answer{}, Expired
		case <-ctx.Done():
			return Answer{}, Ended
		}
	}
}

func (d *Desk) seat(asked *place) Denial {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.waiting) >= maxWaiting {
		return Denial{Cause: ByFullDesk, Limit: maxWaiting}
	}
	mine := 0
	for _, other := range d.waiting {
		if other.Session == asked.Session {
			mine++
		}
	}
	if mine >= maxPerSession {
		return Denial{Cause: ByFullSession, Session: asked.Session, Limit: maxPerSession}
	}
	d.waiting[asked.ID] = asked
	return Denial{}
}

func (d *Desk) leave(asked *place) (Answer, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.waiting, asked.ID)
	select {
	case answer := <-asked.answer:
		return answer, true
	default:
		return Answer{}, false
	}
}

func (d *Desk) keep(answered Waiting, scope Scope) {
	switch scope {
	case ForSession:
		if !d.needs.Sessions.Agree(answered.Session, answered.Request) {
			d.needs.Report(Trouble{Problem: SessionStopped, Request: answered.Request, Session: answered.Session})
		}
	case Always:
		d.keepRule(answered.Request)
	case Once, Refused:
	}
}

func (d *Desk) keepRule(request approval.Request) {
	if d.needs.Hides(request) {
		d.needs.Report(Trouble{Problem: SubjectHidden, Request: request})
		return
	}
	rule, exact := approval.RuleFor(request.Tool, request.Subject)
	if !exact {
		d.needs.Report(Trouble{Problem: SubjectInexact, Request: request})
		return
	}
	if err := d.needs.Rules.Agree(rule); err != nil {
		d.needs.Report(Trouble{Problem: RuleNotKept, Request: request, Rule: rule, Err: err})
	}
}

// Settle hands the answer to the request, and reports whether that request was still waiting for one.
func (d *Desk) Settle(id string, answer Answer) bool {
	if !d.deliver(id, answer) {
		return false
	}
	if answer.Decision() != approval.Allow {
		return true
	}
	if err := d.needs.Ledger.RecordApproval(d.needs.Now(), answer.Remote); err != nil {
		d.needs.Report(Trouble{Problem: GrantNotCounted, Err: err})
	}
	return true
}

func (d *Desk) deliver(requestID string, answer Answer) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	asked := d.waiting[requestID]
	if asked == nil || !d.needs.Now().Before(asked.Deadline) {
		return false
	}
	delete(d.waiting, requestID)
	asked.answer <- answer
	return true
}

// Find returns the waiting request that requestID names.
func (d *Desk) Find(requestID string) (Waiting, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	asked := d.waiting[requestID]
	if asked == nil {
		return Waiting{}, false
	}
	return asked.Waiting, true
}

// Waiting returns every request that waits, in no order.
func (d *Desk) Waiting() []Waiting {
	d.mu.Lock()
	defer d.mu.Unlock()
	all := make([]Waiting, 0, len(d.waiting))
	for _, asked := range d.waiting {
		all = append(all, asked.Waiting)
	}
	return all
}

// RiskOf returns the risk the call that waits was rated at, and false when it was not rated.
func (d *Desk) RiskOf(waiting Waiting) (approval.Risk, bool) {
	return d.needs.Sessions.Risk(waiting.Session, waiting.Request)
}
