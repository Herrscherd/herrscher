// Package handover hands a conversation over to a new session: the source writes a brief of what it knows, the target opens on
// the same account and connection, and the brief becomes its first message.
package handover

import (
	"context"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/session/roster"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

// Session is what a handover reads of a session.
type Session struct {
	Name       string
	Vendor     string
	Account    string
	Connection string
	Language   i18n.Language
}

// Destination says where the new session works. An empty field leaves the choice to the host.
type Destination struct {
	Project string
	Model   string
	Vendor  string
	Host    string
	Under   string
	Channel string
}

// Order is a handover someone asks for. Caller is the session that asks, empty for a person. Account replaces the account of
// the source when AccountChosen is set, even empty.
type Order struct {
	Destination

	Caller        string
	Source        string
	Target        string
	Account       string
	AccountChosen bool
}

// Opening is the new session to open. Parent is the session it answers to, empty when it answers to nobody.
type Opening struct {
	Destination

	Name    string
	Account string
	Parent  string
}

// Handover is a conversation handed over. Opened is what the host answered when it opened the session.
type Handover struct {
	Account string
	Opened  string
	Brief   string
}

// Sessions is what a handover asks of the recorded sessions. Root is the session at the top of the tree of name.
type Sessions interface {
	Find(name string) (Session, bool)
	Root(name string) string
	UseConnection(name, connection string) error
}

// Openings opens the new session. RefusesAccount tells whether err refuses the account an opening asked for.
type Openings interface {
	CheckHost(host string) error
	CheckAccount(ctx context.Context, opening Opening) error
	Open(ctx context.Context, opening Opening) (string, error)
	RefusesAccount(err error) bool
}

// Needs is what a handover asks of its host. Ask runs a task in a session and returns its answer, and Send gives target a
// message from another session.
type Needs struct {
	Sessions Sessions
	Openings Openings
	Ask      func(ctx context.Context, session, task string) (string, error)
	Send     func(ctx context.Context, target, from, text string) error
	Now      func() time.Time
}

// Desk hands conversations over.
type Desk struct {
	needs Needs
	quota *quota
}

// New returns a desk that has handed nothing over yet.
func New(needs Needs) *Desk {
	return &Desk{needs: needs, quota: newQuota(needs.Now)}
}

// HandOver opens the target of order and gives it the brief of the source. A session that asks is bounded by the quota of its
// tree, a person is not.
func (d *Desk) HandOver(ctx context.Context, order Order) (Handover, error) {
	source, err := d.admit(order)
	if err != nil {
		return Handover{}, err
	}
	opening := order.opening(source)
	if err := d.needs.Openings.CheckAccount(ctx, opening); err != nil {
		return Handover{}, d.explain(order, opening, err)
	}
	if order.Caller != "" {
		release, err := d.quota.take(d.needs.Sessions.Root(order.Caller))
		if err != nil {
			return Handover{}, err
		}
		defer release()
	}
	return d.run(ctx, order, source, opening)
}

func (d *Desk) admit(order Order) (Session, error) {
	if err := order.check(); err != nil {
		return Session{}, err
	}
	if err := d.needs.Openings.CheckHost(order.Host); err != nil {
		return Session{}, err
	}
	if order.Source == "" {
		return Session{}, ErrNoSource
	}
	return d.find(order.Source)
}

func (d *Desk) run(ctx context.Context, order Order, source Session, opening Opening) (Handover, error) {
	brief, err := d.needs.Ask(ctx, order.Source, briefTask(source.Language))
	if err != nil {
		return Handover{}, &BriefError{Source: order.Source, Cause: err}
	}
	opened, err := d.needs.Openings.Open(ctx, opening)
	if err != nil {
		return Handover{}, d.explain(order, opening, err)
	}
	if err := d.keepConnection(order); err != nil {
		return Handover{}, err
	}
	if err := d.needs.Send(ctx, order.Target, order.Source, firstMessage(order.Source, brief)); err != nil {
		return Handover{}, &UndeliveredError{Target: order.Target, Cause: err}
	}
	return Handover{Account: opening.Account, Opened: opened, Brief: brief}, nil
}

func (d *Desk) keepConnection(order Order) error {
	target, err := d.find(order.Target)
	if err != nil {
		return err
	}
	source, _ := d.needs.Sessions.Find(order.Source)
	if source.Connection == "" || source.Vendor != target.Vendor {
		return nil
	}
	return d.needs.Sessions.UseConnection(target.Name, source.Connection)
}

func (d *Desk) find(name string) (Session, error) {
	session, found := d.needs.Sessions.Find(name)
	if !found {
		return Session{}, &roster.NotFoundError{Name: name}
	}
	return session, nil
}

func (d *Desk) explain(order Order, opening Opening, err error) error {
	if order.AccountChosen || opening.Account == "" || !d.needs.Openings.RefusesAccount(err) {
		return err
	}
	return &InheritedAccountError{Order: order, Account: opening.Account, Cause: err}
}

func (o Order) check() error {
	if o.Under != "" && o.Channel != "" {
		return ErrTwoPlaces
	}
	if o.Caller == "" {
		return nil
	}
	if o.Under != "" || o.Channel != "" {
		return ErrAgentPlace
	}
	if o.Host != "" {
		return ErrAgentHost
	}
	return nil
}

func (o Order) opening(source Session) Opening {
	opening := Opening{Name: o.Target, Account: source.Account, Destination: o.Destination}
	if o.AccountChosen {
		opening.Account = o.Account
	}
	if o.Caller != "" {
		opening.Parent = o.Source
	}
	return opening
}
