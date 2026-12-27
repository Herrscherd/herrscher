package launchview

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
	"github.com/Herrscherd/herrscher/core/usage"
)

// Hosts checks an account on another machine.
type Hosts interface {
	CheckAccount(ctx context.Context, host, vendor, account string) error
}

// Fallback moves a launch to another account once the planned one has no quota left.
type Fallback interface {
	Balance(ctx context.Context, vendor, planned string) usage.Choice
	TokenConnection(ctx context.Context, person, vendor string) bool
}

// Accounts checks and balances the accounts a session launches on. A nil Fallback keeps every session on its planned account.
type Accounts struct {
	Store       *state.State
	Local       sessionstore.Profiles
	Hosts       Hosts
	Connections *connection.Directory
	Fallback    Fallback
}

// Check refuses an account that the machine named host does not have for vendor.
func (a Accounts) Check(ctx context.Context, host, vendor, account string) error {
	if host == "" {
		return a.Local.Check(vendor, account)
	}
	return a.Hosts.CheckAccount(ctx, host, vendor, account)
}

// CheckConnection refuses a connection the caller may not launch vendor on.
func (a Accounts) CheckConnection(ctx context.Context, vendor, connID string) error {
	return a.Connections.Admit(ctx, vendor, connID)
}

// MaySwitch reports whether a launch may leave its planned account.
func (a Accounts) MaySwitch() bool {
	return a.Fallback != nil
}

// CallerHasOwnKey reports whether the caller is a known person with a key of their own for vendor.
func (a Accounts) CallerHasOwnKey(ctx context.Context, vendor string) bool {
	actor, err := a.Store.ActorOfPrincipal(contracts.PrincipalFrom(ctx))
	return err == nil && actor.Linked() && a.Fallback.TokenConnection(ctx, actor.Person, vendor)
}

// Balance returns the account to launch vendor on, from the one planned.
func (a Accounts) Balance(ctx context.Context, vendor, planned string) launch.Balance {
	choice := a.Fallback.Balance(ctx, vendor, planned)
	return launch.Balance{Outcome: outcomeOf(choice.Outcome), From: choice.From, To: choice.To}
}

func outcomeOf(outcome usage.ChoiceOutcome) launch.Outcome {
	switch outcome {
	case usage.ChoiceSwitched:
		return launch.Switched
	case usage.ChoiceNoQuota:
		return launch.Exhausted
	case usage.ChoiceKept:
		return launch.Kept
	}
	return launch.Kept
}
