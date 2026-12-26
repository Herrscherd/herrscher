package launch

import (
	"context"
	"log/slog"
)

// Agents reads the agents a session can run.
type Agents interface {
	InUse() string
	Profile(name string) (Profile, bool)
}

// Vendors knows the providers installed on this machine. Resolve names the one a launch runs on, and Expected answers the same question from what is already known, without asking a provider for its models.
type Vendors interface {
	Resolve(ctx context.Context, vendor, model, cmd string) (string, error)
	Expected(vendor, model, cmd string) string
	Installed(vendor string) bool
	Enabled(vendor string) (bool, error)
	Down(vendor string) bool
}

// Models knows the models a provider serves. CatalogOnly reports a daemon that runs nothing but a model of its catalogue.
type Models interface {
	Check(ctx context.Context, vendor, model string) error
	CheckEffort(ctx context.Context, cmd, model, effort string) error
	Default() string
	VendorDefault(vendor string) string
	CatalogOnly() bool
}

// Accounts knows the accounts and the connections that can pay for a session. An empty host is this machine. MaySwitch reports whether a spent account gives way to another one: CallerHasOwnKey and Balance are only asked when it does.
type Accounts interface {
	Check(ctx context.Context, host, vendor, account string) error
	CheckConnection(ctx context.Context, vendor, connection string) error
	MaySwitch() bool
	CallerHasOwnKey(ctx context.Context, vendor string) bool
	Balance(ctx context.Context, vendor, planned string) Balance
}

// Outcome says what the balance of the accounts of a provider gives.
type Outcome int

const (
	// Kept leaves the session on its planned account.
	Kept Outcome = iota
	// Switched moves the session to an account that has quota left.
	Switched
	// Exhausted finds no account with quota left.
	Exhausted
)

// Balance is the account a new session should spend on: From is the planned one, To the one that replaces it.
type Balance struct {
	Outcome Outcome
	From    string
	To      string
}

// Needs is what a Chooser works with. Every field is required.
type Needs struct {
	Agents     Agents
	Vendors    Vendors
	Models     Models
	Accounts   Accounts
	DefaultCmd string
	Log        *slog.Logger
}
