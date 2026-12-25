package consent

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
)

const pushText = "Bash(git push)"

func push() approval.Request {
	return approval.Request{Tool: "Bash", Subject: "git push"}
}

type quietRoom struct{}

func (quietRoom) Show(context.Context, approvaldesk.Waiting) {}
func (quietRoom) Remind(context.Context, string)             {}
func (quietRoom) Close(string, approvaldesk.Outcome)         {}

type forgetfulSessions struct{}

func (forgetfulSessions) Agreed(string, approval.Request) bool                    { return false }
func (forgetfulSessions) Agree(string, approval.Request) bool                     { return true }
func (forgetfulSessions) Risk(string, approval.Request) (approval.Risk, bool)     { return 0, false }
func (forgetfulSessions) RecordRisk(string, approval.Request, approval.Risk)      {}
func (forgetfulSessions) Audience(string) approvaldesk.Audience                   { return quietRoom{} }
func (forgetfulSessions) RecordApproval(time.Time) error                          { return nil }
func (forgetfulSessions) HumanDecides(args []string) (decides bool, matched bool) { return false, true }

type counter struct {
	*Broker

	desk    *approvaldesk.Desk
	posture Posture
}

func openCounter(posture Posture) *counter {
	desk := approvaldesk.New(approvaldesk.Needs{
		Sessions:      forgetfulSessions{},
		Ledger:        forgetfulSessions{},
		Tree:          forgetfulSessions{},
		Hides:         func(approval.Request) bool { return false },
		ReminderAfter: func() time.Duration { return 0 },
		Report:        func(approvaldesk.Trouble) {},
		Now:           time.Now,
		NewID:         func() string { return "a1" },
	})
	broker := New(Needs{
		Messages:  clitext.NewMessages(),
		Language:  func() i18n.Language { return i18n.English },
		Desk:      desk,
		PostureOf: func(string) Posture { return posture },
	})
	return &counter{Broker: broker, desk: desk, posture: posture}
}

func asking() Posture {
	return Posture{Policy: approval.Policy{{Decision: approval.Ask, Tool: "*"}}, Mode: approval.ModeAsk, Person: "sam", Wait: time.Hour}
}

func ruling(decision approval.Decision, tool, pattern string) Posture {
	return Posture{Policy: approval.Policy{{Decision: decision, Tool: tool, Pattern: pattern}}, Mode: approval.ModeAsk, Wait: time.Hour}
}

func (c *counter) answeredWith(t *testing.T, answer approvaldesk.Answer) approvaldesk.Waiting {
	t.Helper()
	synctest.Wait()
	waiting, waits := c.desk.Find("a1")
	if !waits || !c.desk.Settle("a1", answer) {
		t.Fatal("nothing waits for a person")
	}
	return waiting
}
