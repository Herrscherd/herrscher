// Package hosted runs the connector families of the daemon: it signs the operator in, reminds them of what their instances ask, and keeps the instances in sync.
package hosted

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/connectors"
)

const (
	noticeFamily   = "Family"
	noticeInstance = "Instance"
	noticeKind     = "Kind"
	noticeLink     = "Link"
	noticeCommand  = "Command"
	noticeText     = "Text"
)

// ErrQuietHours reports a reminder kept for later because the operator asked not to be disturbed now.
var ErrQuietHours = errors.New("the operator is in their quiet hours")

// Voice speaks to the operator through the sessions. Reaches reports whether a session has a place only the operator reads, and Language the language they read it in. Tell writes there. Ask writes in the session itself, and fails when nobody would read it. Raise keeps the notice, then writes it in each of the sessions it reads, or in the first one to open when it reads none: a session that opens during the read still gets it.
type Voice interface {
	Reaches(session string) bool
	Language(session string) i18n.Language
	Tell(ctx context.Context, session string, notice contracts.Notice)
	Ask(session string, notice contracts.Notice) error
	Raise(sessions func() []string, notice contracts.Notice)
}

// Gateways lists the gateways open now.
type Gateways func() []gateway.Gateway

// LeftReminder is a reminder of an earlier run that could not be taken back, with how to try again.
type LeftReminder struct {
	Key      connectors.ReminderKey
	Withdraw connectors.Withdrawal
}

// Posts keeps the private posts of a family until each is taken back, across restarts. Ready reports why a post could not be. Link posts a sign in link and fails when the operator may not have it. Remind posts a reminder, reports whether they can read it, and fails with ErrQuietHours when it waits. Withdrawal takes back every post made under a key. TakeBackLeft takes back the links and the unconfirmed reminders of the previous run, returns the reminders it could not, and calls undrawn once for a post nobody can take back any more.
type Posts interface {
	Ready() error
	Link(ctx context.Context, session string, notice contracts.Notice) (connectors.Withdrawal, error)
	Remind(ctx context.Context, session string, key connectors.ReminderKey, notice contracts.Notice) (connectors.Withdrawal, bool, error)
	Withdrawal(key connectors.ReminderKey, gateways Gateways) connectors.Withdrawal
	TakeBackLeft(ctx context.Context, gateways Gateways, undrawn func()) ([]LeftReminder, error)
}

// Needs is everything a family runs on. Sessions names the stored sessions, Texts renders a text of the connector's own catalogue, and TerminalAdd writes the command that adds an instance from a terminal.
type Needs struct {
	Service     connectors.Service
	Voice       Voice
	Posts       Posts
	Reminders   *connectors.Reminders
	Sessions    func() []string
	Texts       func(lang i18n.Language) func(key string, params map[string]any) string
	TerminalAdd func(family string, request connectors.AddRequest) string
}

// Family is one connector family the daemon runs.
type Family struct {
	needs Needs
	name  string
}

// NewFamily returns the family of the connector of needs.Service.
func NewFamily(needs Needs) *Family {
	return &Family{needs: needs, name: needs.Service.Connector().Family()}
}

// Name is the first word of the commands of the family.
func (f *Family) Name() string { return f.name }

// Service is the service of the connector.
func (f *Family) Service() connectors.Service { return f.needs.Service }

// Enrolment adds the instances the sessions ask for, each tied to a person by ownership.
func (f *Family) Enrolment(ownership connectors.Ownership) *connectors.Enrolment {
	return connectors.NewEnrolment(f.needs.Service, operator{family: f}, ownership)
}

// Retirement removes an instance and the reminders the operator still sees of it.
func (f *Family) Retirement() connectors.Retirement {
	return connectors.NewRetirement(f.needs.Service, f.needs.Reminders, f.reminderStuck)
}

// Reconnect tells the operator beside session to sign in to instance again.
func (f *Family) Reconnect(ctx context.Context, session string, instance connectors.Instance) {
	f.needs.Voice.Tell(ctx, session, f.notice(contracts.CodeConnectorReconnect, instance.Name, contracts.Text(noticeKind, instance.Kind)))
}

func (f *Family) notice(code contracts.Code, instance string, args ...contracts.Arg) contracts.Notice {
	named := []contracts.Arg{contracts.Text(noticeFamily, f.name), contracts.Text(noticeInstance, instance)}
	return contracts.Notice{Code: code, Args: append(named, args...)}
}

func (f *Family) raise(code contracts.Code) {
	f.needs.Voice.Raise(f.needs.Sessions, contracts.Notice{Code: code, Args: []contracts.Arg{contracts.Text(noticeFamily, f.name)}})
}

func (f *Family) reminderStuck(instance string) {
	f.needs.Voice.Raise(f.reachedAlone, f.notice(contracts.CodeConnectorWithdrawStuck, instance))
}

func (f *Family) reachedAlone() []string {
	if session, ok := f.reachedSession(); ok {
		return []string{session}
	}
	return nil
}

func (f *Family) reachedSession() (string, bool) {
	for _, session := range f.needs.Sessions() {
		if f.needs.Voice.Reaches(session) {
			return session, true
		}
	}
	return "", false
}
