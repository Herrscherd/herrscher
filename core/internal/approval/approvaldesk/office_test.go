package approvaldesk_test

import (
	"context"
	"slices"
	"strconv"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
)

const (
	perSession = 8
	perDesk    = 40
)

type runningSession struct {
	mu       sync.Mutex
	agreed   []approval.Request
	risks    map[approval.Request]approval.Risk
	shown    []approvaldesk.Waiting
	reminded []string
	outcomes []approvaldesk.Outcome
}

func (s *runningSession) Show(_ context.Context, waiting approvaldesk.Waiting) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.shown = append(s.shown, waiting)
}

func (s *runningSession) Remind(_ context.Context, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reminded = append(s.reminded, id)
}

func (s *runningSession) Close(_ string, outcome approvaldesk.Outcome) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.outcomes = append(s.outcomes, outcome)
}

type stoppedSession struct{}

func (stoppedSession) Show(context.Context, approvaldesk.Waiting) {}
func (stoppedSession) Remind(context.Context, string)             {}
func (stoppedSession) Close(string, approvaldesk.Outcome)         {}

type memorySessions map[string]*runningSession

func (m memorySessions) Agreed(session string, request approval.Request) bool {
	running := m[session]
	return running != nil && slices.Contains(running.agreed, request)
}

func (m memorySessions) Agree(session string, request approval.Request) bool {
	running := m[session]
	if running == nil {
		return false
	}
	running.agreed = append(running.agreed, request)
	return true
}

func (m memorySessions) Risk(session string, request approval.Request) (approval.Risk, bool) {
	if m[session] == nil {
		return 0, false
	}
	risk, known := m[session].risks[request]
	return risk, known
}

func (m memorySessions) RecordRisk(session string, request approval.Request, risk approval.Risk) {
	if running := m[session]; running != nil {
		running.risks[request] = risk
	}
}

func (m memorySessions) Audience(session string) approvaldesk.Audience {
	if running := m[session]; running != nil {
		return running
	}
	return stoppedSession{}
}

type memoryRules struct {
	rules []approval.Rule
	err   error
}

func (m *memoryRules) Agree(rule approval.Rule) error {
	if m.err != nil {
		return m.err
	}
	m.rules = append(m.rules, rule)
	return nil
}

type memoryLedger struct {
	grants int
	remote int
	err    error
}

func (m *memoryLedger) RecordApproval(_ time.Time, remote bool) error {
	m.grants++
	if remote {
		m.remote++
	}
	return m.err
}

type personalVerbs struct{}

func (personalVerbs) HumanDecides(args []string) (bool, bool) {
	return len(args) > 0 && args[0] == "device", true
}

type office struct {
	desk          *approvaldesk.Desk
	session       *runningSession
	rules         *memoryRules
	ledger        *memoryLedger
	troubles      []approvaldesk.Trouble
	reminderAfter time.Duration
	judge         func() (approval.Risk, error)
	judged        int
	numbered      int
}

func openOffice() *office {
	o := &office{
		session: &runningSession{risks: make(map[approval.Request]approval.Risk)},
		rules:   &memoryRules{},
		ledger:  &memoryLedger{},
		judge:   func() (approval.Risk, error) { return 0, approvaldesk.ErrNoJudge },
	}
	o.desk = approvaldesk.New(approvaldesk.Needs{
		Sessions:      memorySessions{"review": o.session},
		Rules:         o.rules,
		Ledger:        o.ledger,
		Judge:         o.rate,
		Tree:          personalVerbs{},
		Hides:         func(request approval.Request) bool { return request.Shown != "" },
		ReminderAfter: func() time.Duration { return o.reminderAfter },
		Report:        func(trouble approvaldesk.Trouble) { o.troubles = append(o.troubles, trouble) },
		Now:           time.Now,
		NewID:         o.number,
	})
	return o
}

func (o *office) rate(context.Context, approval.Request) (approval.Risk, error) {
	o.judged++
	return o.judge()
}

func (o *office) number() string {
	o.numbered++
	return "request-" + strconv.Itoa(o.numbered)
}

func (o *office) problems() []approvaldesk.Problem {
	problems := make([]approvaldesk.Problem, len(o.troubles))
	for index := range o.troubles {
		problems[index] = o.troubles[index].Problem
	}
	return problems
}

type verdict struct {
	decision approval.Decision
	denial   approvaldesk.Denial
}

func (o *office) submit(ctx context.Context, question approvaldesk.Question) <-chan verdict {
	decided := make(chan verdict, 1)
	go func() {
		decision, denial := o.desk.Decide(ctx, question)
		decided <- verdict{decision: decision, denial: denial}
	}()
	synctest.Wait()
	return decided
}

func (o *office) onlyWaiting(t *testing.T) approvaldesk.Waiting {
	t.Helper()
	waiting := o.desk.Waiting()
	if len(waiting) != 1 {
		t.Fatalf("%d requests wait, want 1", len(waiting))
	}
	return waiting[0]
}

func push() approval.Request {
	return approval.Request{Tool: "Bash", Subject: "git push origin main"}
}

func asking(session string, request approval.Request) approvaldesk.Question {
	return approvaldesk.Question{
		Session: session,
		Request: request,
		Policy:  approval.Policy{{Decision: approval.Ask, Tool: "*"}},
		Mode:    approval.ModeAsk,
		Wait:    time.Minute,
	}
}
