package connectors

import (
	"context"
	"errors"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	// SignInWait is how long a sign in a session asked for waits for the operator.
	SignInWait = 10 * time.Minute
	// WithdrawWait bounds the withdrawal of what was posted to the operator.
	WithdrawWait = 30 * time.Second
)

var (
	// ErrAddOutside reports an enrolment that no session asks for.
	ErrAddOutside = localized.NewSentinel(clitext.HostFaultConnectorAddOutside, "add from the daemon is how a session asks the operator for an instance; from a terminal, run `herrscher <family> add`")
	// ErrSignInBusy reports a sign in asked for while another one waits for the operator.
	ErrSignInBusy = localized.NewSentinel(clitext.HostFaultConnectorSignInBusy, "another sign in is waiting for the operator: try again once it ends")
	// ErrSignInLate reports a sign in the operator did not finish within SignInWait.
	ErrSignInLate = localized.NewSentinel(clitext.HostFaultConnectorSignInLate, "the operator did not sign in before the deadline, so nothing was connected")
	// ErrSignInNowhere reports a sign in whose link would only reach places a session reads.
	ErrSignInNowhere = localized.NewSentinel(clitext.HostFaultConnectorSignInNowhere, "none of the session's gateways can post a message that no session reads, so the sign in link has nowhere safe to go: connect the instance from a terminal with `herrscher <family> add`")
)

// SignInLink is the address the operator opens to sign in to Instance. Browser is set when the sign in ends in the browser that opened it.
type SignInLink struct {
	Instance Instance
	URL      string
	Browser  bool
}

// OperatorChannel reaches the operator beside a session, where that session does not read. Reaches reports whether a post from a session has somewhere safe to go, and Ready why a post could not be withdrawn after a restart. SendLink always returns how to withdraw what it posted, and ErrSignInNowhere when it posted nothing. LinkStays warns that a link could not be withdrawn. Ask hands a request to the operator, who runs it from a terminal. Texts writes in the language the operator reads a session in.
type OperatorChannel interface {
	Reaches(session string) bool
	Ready() error
	SendLink(ctx context.Context, session string, link SignInLink) (Withdrawal, error)
	LinkStays(ctx context.Context, session, instance string)
	Ask(session string, request AddRequest) error
	Texts(session string) func(key string, params map[string]any) string
}

// Ownership ties an instance to the person whose session asks for it. CheckNew refuses a name a connection already holds. Claim records the instance as a connection of that person, and as their default when byDefault is set.
type Ownership interface {
	CheckNew(caller Caller, instance string) error
	Claim(caller Caller, instance string, byDefault bool) error
}

// Enrolled is what became of a request: the instance now in the catalogue, or the one the operator was asked to add.
type Enrolled struct {
	Instance Instance
	Asked    bool
}

// Enrolment adds the instances the sessions ask for. One sign in at a time waits for the operator.
type Enrolment struct {
	service   Service
	operator  OperatorChannel
	ownership Ownership
	waiting   sync.Mutex
}

// NewEnrolment returns the enrolment of the instances of service.
func NewEnrolment(service Service, operator OperatorChannel, ownership Ownership) *Enrolment {
	return &Enrolment{service: service, operator: operator, ownership: ownership}
}

// Review refuses form as Enrol would, before the operator is asked to approve it.
func (e *Enrolment) Review(ctx context.Context, caller Caller, form AddForm) error {
	request, err := e.service.ParseAdd(form)
	if err != nil {
		return err
	}
	if caller.Incarnation == "" {
		return ErrNoIncarnation
	}
	if request.interactive() {
		err = e.reachable(caller)
		if err != nil {
			return err
		}
	}
	return e.service.Free(ctx, request.Name)
}

func (e *Enrolment) reachable(caller Caller) error {
	if err := e.operator.Ready(); err != nil {
		return err
	}
	if !e.operator.Reaches(caller.Session) {
		return ErrSignInNowhere
	}
	return nil
}

// Enrol adds the instance form asks for, for the person of caller. A kind the operator signs in to waits for that sign in, and a kind that takes a secret is only asked for.
func (e *Enrolment) Enrol(ctx context.Context, caller Caller, form AddForm) (Enrolled, error) {
	if caller.Session == "" {
		return Enrolled{}, ErrAddOutside
	}
	if caller.Incarnation == "" {
		return Enrolled{}, ErrNoIncarnation
	}
	request, err := e.service.ParseAdd(form)
	if err != nil {
		return Enrolled{}, err
	}
	err = e.service.CheckPeers(contracts.PluginConfig{Settings: request.instance().Settings})
	if err != nil {
		return Enrolled{}, err
	}
	err = e.service.Free(ctx, request.Name)
	if err != nil {
		return Enrolled{}, err
	}
	switch {
	case request.interactive():
		return e.signIn(ctx, caller, request)
	case request.Kind.SignIn == connector.SignInNone:
		return e.connect(ctx, caller, request, func(instance Instance) error { return e.service.Add(ctx, instance, nil) })
	}
	return e.ask(ctx, caller, request)
}

func (e *Enrolment) ask(ctx context.Context, caller Caller, request AddRequest) (Enrolled, error) {
	if err := e.operator.Ask(caller.Session, request); err != nil {
		return Enrolled{}, err
	}
	if err := e.service.RecordAdd(ctx, caller, request.Name.String(), OutcomeRequested, nil); err != nil {
		return Enrolled{}, err
	}
	return Enrolled{Instance: request.instance(), Asked: true}, nil
}

func (e *Enrolment) signIn(ctx context.Context, caller Caller, request AddRequest) (Enrolled, error) {
	if !e.waiting.TryLock() {
		return Enrolled{}, ErrSignInBusy
	}
	defer e.waiting.Unlock()
	if err := e.reachable(caller); err != nil {
		return Enrolled{}, err
	}
	run := e.signInTyped
	if request.Kind.SignIn == connector.SignInOAuth {
		run = e.signInBrowser
	}
	return e.connect(ctx, caller, request, func(instance Instance) error { return run(ctx, caller.Session, instance) })
}

func (e *Enrolment) connect(ctx context.Context, caller Caller, request AddRequest, add func(Instance) error) (Enrolled, error) {
	instance := request.instance()
	err := e.ownership.CheckNew(caller, instance.Name)
	if err == nil {
		err = add(instance)
	}
	if err == nil {
		err = e.claim(ctx, caller, request)
	}
	err = e.service.RecordAdd(ctx, caller, instance.Name, OutcomeDone, err)
	if err != nil {
		return Enrolled{}, err
	}
	return Enrolled{Instance: instance}, nil
}

func (e *Enrolment) claim(ctx context.Context, caller Caller, request AddRequest) error {
	name := request.Name.String()
	err := e.ownership.Claim(caller, name, request.Default)
	if err == nil {
		return nil
	}
	_, removeErr := e.service.Remove(context.WithoutCancel(ctx), name)
	return errors.Join(err, removeErr)
}

func (e *Enrolment) signInTyped(ctx context.Context, session string, instance Instance) error {
	return e.withLink(ctx, session, instance, func(signInCtx context.Context, link func(SignInLink)) error {
		run := connector.SignInRun{
			Link: func(address, _ string) { link(SignInLink{Instance: instance, URL: address}) },
			Text: e.operator.Texts(session),
		}
		return e.service.SignInRecorded(signInCtx, instance, run, func(write func() error) error { return write() })
	})
}

func (e *Enrolment) signInBrowser(ctx context.Context, session string, instance Instance) error {
	return e.withLink(ctx, session, instance, func(signInCtx context.Context, link func(SignInLink)) error {
		text := e.operator.Texts(session)
		pages := OAuthPages{Success: text(clitext.ConnectorOAuthPageSuccess, nil), Failure: text(clitext.ConnectorOAuthPageFailure, nil)}
		return e.service.ConnectOAuth(signInCtx, instance, func(address string) { link(SignInLink{Instance: instance, URL: address, Browser: true}) }, pages, nil)
	})
}

func (e *Enrolment) withLink(ctx context.Context, session string, instance Instance, sign func(signInCtx context.Context, link func(SignInLink)) error) error {
	timed, cancel := context.WithTimeoutCause(ctx, SignInWait, ErrSignInLate)
	defer cancel()
	signInCtx, abort := context.WithCancelCause(timed)
	defer abort(nil)
	links := &postedLinks{wait: WithdrawWait}
	defer func() {
		links.close()
		if !links.withdraw(ctx) {
			e.operator.LinkStays(context.WithoutCancel(ctx), session, instance.Name)
		}
	}()
	err := sign(signInCtx, func(link SignInLink) {
		links.post(func() (Withdrawal, error) { return e.operator.SendLink(signInCtx, session, link) }, abort)
	})
	if cause := context.Cause(signInCtx); err != nil && cause != nil {
		err = errors.Join(cause, err)
	}
	return err
}
