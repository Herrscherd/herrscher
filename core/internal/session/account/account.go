// Package account changes the account a session works under, and takes its conversation along.
package account

import (
	"context"
	"errors"
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/conversation"
	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
)

const vendorDefault = ""

// Session is what an account change reads of a recorded session.
type Session struct {
	Name        string
	Vendor      string
	Host        string
	Account     string
	ResumeToken string
	Cmd         string
	Dir         string
	Project     string
	RemoteDir   string
}

// Change is the account asked for a session. Fresh starts a new conversation instead of taking the current one along.
type Change struct {
	Session string
	Account string
	Fresh   bool
}

func (c Change) carries(session Session) bool {
	return !c.Fresh && session.ResumeToken != "" && session.Account != c.Account
}

// Profile is one account of a backend.
type Profile struct {
	Name    string
	Default bool
}

// Listing is what a session may choose from. Profiles stays empty when the session runs on another machine.
type Listing struct {
	Vendor   string
	Host     string
	Account  string
	Profiles []Profile
}

// Sessions finds the recorded sessions and records their account. A write returns a roster.NotFoundError when the session is gone, and refuses a session that changed since it was read.
type Sessions interface {
	Find(name string) (Session, bool)
	Record(read Session, account string, fresh bool) error
	RecordCarried(read Session, account, token string) error
}

// Needs is what the desk asks of its host. Claim holds the turn of a session. Restart starts its bridge again.
type Needs struct {
	Sessions Sessions
	Profiles Profiles
	Claim    func(name string) (release func(), free bool)
	Ends     func(session Session) (End, error)
	Restart  func(ctx context.Context, name string) error
}

// Desk lists and changes the accounts of the sessions.
type Desk struct {
	needs Needs
}

// New returns a desk that works through needs.
func New(needs Needs) *Desk {
	return &Desk{needs: needs}
}

// List returns the accounts the session named name may choose from.
func (d *Desk) List(name string) (Listing, error) {
	session, found := d.needs.Sessions.Find(name)
	if !found {
		return Listing{}, &roster.NotFoundError{Name: name}
	}
	listing := Listing{Vendor: session.Vendor, Host: session.Host, Account: session.Account}
	if session.Host != "" {
		return listing, nil
	}
	profiles, err := d.needs.Profiles.Of(session.Vendor)
	listing.Profiles = profiles
	return listing, err
}

// Set changes the account of a session that is not in a turn, then restarts its bridge.
func (d *Desk) Set(ctx context.Context, change Change) error {
	release, free := d.needs.Claim(change.Session)
	if !free {
		return fmt.Errorf("%s: %w", change.Session, lifecycle.ErrInTurn)
	}
	defer release()
	session, found := d.needs.Sessions.Find(change.Session)
	if !found {
		return &roster.NotFoundError{Name: change.Session}
	}
	end, err := d.needs.Ends(session)
	if err != nil {
		return err
	}
	if refused := CheckChoice(ctx, end, change.Account); refused != nil {
		return refused
	}
	if missing := requireBackend(session); missing != nil {
		return missing
	}
	if failure := d.apply(ctx, end, session, change); failure != nil {
		return failure
	}
	return d.restart(ctx, session.Name)
}

// CheckChoice asks end whether account can be used. The default of the vendor and the login of the machine always can.
func CheckChoice(ctx context.Context, end End, account string) error {
	if account == vendorDefault || account == contracts.NativeProfile {
		return nil
	}
	return end.Check(ctx, account)
}

func (d *Desk) apply(ctx context.Context, end End, session Session, change Change) error {
	if !change.carries(session) {
		return d.needs.Sessions.Record(session, change.Account, change.Fresh)
	}
	return d.carry(ctx, end, session, change.Account)
}

func (d *Desk) carry(ctx context.Context, end End, session Session, account string) error {
	copyToken, err := conversation.NewToken()
	if err != nil {
		return err
	}
	carried, err := end.Carry(ctx, Transfer{From: session.Account, To: account, Token: session.ResumeToken, Copy: copyToken})
	if errors.Is(err, conversation.ErrTokenTaken) {
		return fmt.Errorf("%s: %w", session.Name, err)
	}
	if err != nil {
		return errors.Join(fmt.Errorf("%s: %w", session.Name, err), end.Uncarry(ctx, account, copyToken))
	}
	if unsaved := d.needs.Sessions.RecordCarried(session, account, carried); unsaved != nil {
		return errors.Join(unsaved, end.Uncarry(ctx, account, copyToken))
	}
	return nil
}

func (d *Desk) restart(ctx context.Context, name string) error {
	if err := d.needs.Restart(ctx, name); err != nil {
		return fmt.Errorf("%s: %w: %w", name, ErrSavedWithoutRestart, err)
	}
	return nil
}
