// Package healthcheck is what the daemon checks when it is asked for its health: one probe for each service it depends on, and how long an answer is reused.
package healthcheck

import (
	"context"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/health"
)

// Needs is what the checks ask of the daemon. Keys is nil when no key proxy is served, RemoteMemory is nil when the memory runs in the daemon, every other function is required.
type Needs struct {
	Now            func() time.Time
	Daemon         health.Daemon
	ConfigIgnored  []health.ConfigValue
	Keys           func(now time.Time) KeyProxy
	LiveGateways   []string
	Accounts       Accounts
	Models         func(vendor string, access contracts.ProbeAccess) contracts.ProbeAccess
	BackendEnabled func(vendor string) (bool, error)
	Language       func() (string, error)
	Forges         []Forge
	SelfTools      func() health.SelfTools
	AskSelfTools   func(ctx context.Context) (int, error)
	Interfaces     func() []RejectedInterface
	RTK            func() health.RTK
	Connectors     []Connector
	RemoteMemory   func(ctx context.Context) health.RemoteMemory
	Compactors     []string
	Compactions    func() CompactionHistory
	WaitingSession func(vendor string, account contracts.ProfileName, isDefault bool) *health.WaitingSession
}

// KeyProxy is the served key proxy: its address and the pool of keys of each provider.
type KeyProxy struct {
	Listen string
	Pools  []KeyPool
}

// KeyPool is the pool of keys of one provider. Overloaded tells that no key can take a call now because the provider is overloaded.
type KeyPool struct {
	health.Pool

	Provider   string
	Overloaded bool
}

// Account is one named account of a vendor, with the folder its profile is kept in.
type Account struct {
	Vendor  string
	Name    contracts.ProfileName
	Dir     string
	Default bool
}

// Login is what a vendor answers about the sign-in of an account.
type Login int

const (
	// LoginUnknown is a vendor that has no way to tell.
	LoginUnknown Login = iota
	// LoggedOut is an account nobody signed in.
	LoggedOut
	// LoggedIn is an account signed in.
	LoggedIn
)

// Accounts knows the vendor accounts of the operator, whether each one is signed in and the command that signs it in.
type Accounts interface {
	List() ([]Account, error)
	Login(ctx context.Context, vendor string, env map[string]string) (Login, error)
	SignInCommand(ctx context.Context, vendor string, account contracts.ProfileName) (string, error)
}

// Forge is one connection to a code forge.
type Forge struct {
	Name        string
	Host        contracts.ForgeHost
	Credentials forge.Credentials
}

// RejectedInterface is a plugin whose declared interface is not served, with the reason.
type RejectedInterface struct {
	Kind string
	Code contracts.Code
}

// Connector is one connector family: how many instances are connected, and the command it drives when it drives one.
type Connector struct {
	Family    string
	Connected func() (int, error)
	Tool      func(ctx context.Context) (connector.Tool, bool, error)
}

// CompactionHistory is the latest recorded run of each compaction stage, the latest that succeeded and the latest that failed. Partial tells that some of the records could not be read.
type CompactionHistory struct {
	Last      map[string]health.Compaction
	Succeeded map[string]health.Compaction
	Failed    map[string]health.Compaction
	Partial   bool
}
