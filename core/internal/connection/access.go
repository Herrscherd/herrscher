package connection

import (
	"context"
	"errors"
	"slices"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	onceTTL   = time.Hour
	denialTTL = 24 * time.Hour
)

var (
	// ErrAsked reports a connection that cannot be used yet: its managers were asked for it.
	ErrAsked = localized.NewSentinel(clitext.HostFaultAccessAsked, "herrscher: an access question was sent to the owner of this connection: try again once they answer")
	// ErrDenied reports a person whose last request was refused, and who cannot ask again yet.
	ErrDenied = localized.NewSentinel(clitext.HostFaultAccessDenied, "herrscher: the owner of this connection refused to share it: the question is not asked again for a day")
	// ErrNotApprover reports a caller who answers an access question without managing its connection.
	ErrNotApprover = localized.NewSentinel(clitext.HostFaultAccessNotOwner, "herrscher: only the owner of this connection, or a holder of the manage right, answers its access question")
	// ErrNoQuestion reports an answer to a question that is not waiting for one.
	ErrNoQuestion = localized.NewSentinel(clitext.HostFaultNoPendingChoice, "herrscher: no access question waits under that identifier")
)

// AccessLedger keeps the answers to access questions. TakeOnceGrant spends a single use and returns it, RestoreOnceGrant gives it back, and ConnectionApprovers are the persons who answer for a connection.
type AccessLedger interface {
	StandingLedger

	TakeOnceGrant(connID, person string, level contracts.Level, now time.Time) (Grant, bool, error)
	RestoreOnceGrant(grant Grant, now time.Time) error
	AccessDenied(connID, person string, now time.Time) bool
	PutAccessGrant(grant Grant, now time.Time) error
	PutShare(share Share, computed func() (map[string]bool, error)) error
	ConnectionApprovers(connID string) []string
}

// Desk is where the managers of a connection are asked. SessionOf picks the session one of these persons used last, and is empty when none has one. Show asks the question there, and Close tells it was answered.
type Desk interface {
	SessionOf(approvers []string) string
	Show(ctx context.Context, question *Question)
	Close(question *Question, answer Answer)
}

// AccessNeeds is what the access to connections is built from.
type AccessNeeds struct {
	Messages  *clitext.Messages
	Directory *Directory
	Rights    *Rights
	Ledger    AccessLedger
	Leases    Leases
	Desk      Desk
	Clock     func() time.Time
	NewID     func() string
}

// Access lets a person use a connection, and asks its managers when nothing allows it yet.
type Access struct {
	needs     AccessNeeds
	standing  *Standing
	questions *questions
}

// NewAccess builds the access over what it needs. No question waits at first.
func NewAccess(needs AccessNeeds) *Access {
	return &Access{needs: needs, standing: NewStanding(needs.Ledger, needs.Clock), questions: newQuestions(needs.Clock)}
}

// Hold gives a person the use of a connection, at the level they hold on it or at the level wanted when a manager allowed it once. Otherwise it fails with ErrAsked after asking the managers, with ErrDenied while their refusal lasts, or with ErrNotShared when the person cannot be given it.
func (a *Access) Hold(ctx context.Context, connID, person string, level contracts.Level) (Hold, error) {
	hold, err := a.standing.Hold(ctx, connID, person, level)
	if !errors.Is(err, ErrNotShared) {
		return hold, err
	}
	if !a.needs.Ledger.RightOn(connID, person).Kept {
		return Hold{}, ErrNotShared
	}
	grant, allowed, err := a.needs.Ledger.TakeOnceGrant(connID, person, level, a.needs.Clock())
	if err != nil {
		return Hold{}, err
	}
	if allowed {
		return a.holdOnce(grant), nil
	}
	return Hold{}, a.ask(ctx, &Question{Connection: connID, Person: person, Level: level, Origin: ShareOriginAlways})
}

func (a *Access) holdOnce(grant Grant) Hold {
	return Hold{
		Level: grant.Level,
		still: func() bool {
			return a.needs.Ledger.RightOn(grant.Connection, grant.Person).Kept && !a.needs.Ledger.AccessDenied(grant.Connection, grant.Person, a.needs.Clock())
		},
		refund: func() error { return a.needs.Ledger.RestoreOnceGrant(grant, a.needs.Clock()) },
	}
}

// Request is what became of a request: who made it, and whether they could already use the connection.
type Request struct {
	Person string
	Held   bool
}

// Request asks the managers of a connection to share it with the caller at a level, unless they can already use it.
func (a *Access) Request(ctx context.Context, connID string, level contracts.Level) (Request, error) {
	entries, err := a.needs.Directory.Entries()
	if err != nil {
		return Request{}, err
	}
	if _, known := Find(entries, connID); !known {
		return Request{}, Explain(a.needs.Messages, ErrUnknown, connID)
	}
	person, err := a.needs.Rights.callers.Author(ctx)
	if err != nil {
		return Request{}, err
	}
	right := a.needs.Ledger.RightOn(connID, person)
	if !right.Kept {
		return Request{}, ErrNotMember
	}
	if _, held := right.Level(); held {
		return Request{Person: person, Held: true}, nil
	}
	err = a.ask(ctx, &Question{Connection: connID, Person: person, Level: level, Origin: ShareOriginChat})
	if !errors.Is(err, ErrAsked) {
		return Request{}, err
	}
	return Request{Person: person}, nil
}

func (a *Access) ask(ctx context.Context, question *Question) error {
	now := a.needs.Clock()
	if a.needs.Ledger.AccessDenied(question.Connection, question.Person, now) {
		return ErrDenied
	}
	question.ID = a.needs.NewID()
	question.Session = a.needs.Desk.SessionOf(a.needs.Ledger.ConnectionApprovers(question.Connection))
	question.Asked, question.Expires = now, now.Add(questionTTL)
	if a.questions.add(question) {
		a.needs.Desk.Show(ctx, question)
	}
	return ErrAsked
}

// Asked reports whether a question waits under this identifier.
func (a *Access) Asked(questionID string) bool {
	return a.questions.has(questionID)
}

// Pending lists the questions that wait, among those shown in a session the caller follows and those about a connection they manage. A session answers for no connection.
func (a *Access) Pending(ctx context.Context, follows func(session string) bool) []*Question {
	return slices.DeleteFunc(a.questions.pending(), func(question *Question) bool {
		return !follows(question.Session) && !a.mayAnswer(ctx, question.Connection)
	})
}

func (a *Access) mayAnswer(ctx context.Context, connID string) bool {
	caller, err := a.needs.Rights.callers.Caller(ctx)
	return err == nil && caller.Session == "" && a.needs.Rights.Require(ctx, connID) == nil
}

// Answer settles a question for a manager of its connection. The question keeps waiting when the answer cannot be recorded.
func (a *Access) Answer(ctx context.Context, questionID string, answer Answer) error {
	question, waiting := a.questions.take(questionID)
	if !waiting {
		return ErrNoQuestion
	}
	if err := a.settle(ctx, question, answer); err != nil {
		a.questions.restore(question)
		return err
	}
	a.needs.Desk.Close(question, answer)
	return nil
}

func (a *Access) settle(ctx context.Context, question *Question, answer Answer) error {
	if err := a.needs.Rights.Require(ctx, question.Connection); err != nil {
		if errors.Is(err, ErrRight) {
			return ErrNotApprover
		}
		return err
	}
	switch answer {
	case AnswerOnce:
		return a.allowOnce(question)
	case AnswerAlways:
		return a.allowAlways(ctx, question)
	case AnswerDeny:
		return a.deny(question)
	}
	return ErrNoQuestion
}

func (a *Access) allowOnce(question *Question) error {
	now := a.needs.Clock()
	return a.needs.Ledger.PutAccessGrant(Grant{Connection: question.Connection, Person: question.Person, Kind: GrantOnce, Level: question.Level, Expires: now.Add(onceTTL)}, now)
}

func (a *Access) allowAlways(ctx context.Context, question *Question) error {
	author, err := a.needs.Rights.callers.Author(ctx)
	if err != nil {
		return err
	}
	return a.needs.Ledger.PutShare(Share{
		Connection: question.Connection,
		Kind:       ShareToPerson,
		Target:     question.Person,
		Level:      question.Level,
		Origin:     question.Origin,
		GrantedBy:  author,
		CreatedAt:  a.needs.Clock(),
	}, a.needs.Directory.FoundIDs)
}

func (a *Access) deny(question *Question) error {
	now := a.needs.Clock()
	if err := a.needs.Ledger.PutAccessGrant(Grant{Connection: question.Connection, Person: question.Person, Kind: GrantDenied, Expires: now.Add(denialTTL)}, now); err != nil {
		return err
	}
	a.needs.Leases.RevokePerson(question.Connection, question.Person)
	return nil
}
