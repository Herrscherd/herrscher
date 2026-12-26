// Package launchtest gives tests a world of agents, providers, models and accounts a session can be launched in.
package launchtest

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher/core/internal/session/launch"
)

var (
	errUnknownModel = errors.New("unknown model")
	errOtherVendor  = errors.New("model of another vendor")
)

// World is what a launch.Chooser learns of its surroundings. Its zero value knows no agent and refuses nothing; a test changes the fields its case is about, before or after the Chooser is built.
type World struct {
	DefaultAgent string
	Profiles     map[string]launch.Profile

	Commands   map[string]string
	Unresolved error
	Resolved   []string
	Missing    []string
	Down       []string
	Disabled   []string
	ConfigErr  error

	Catalogue     map[string]string
	DaemonModel   string
	VendorModels  map[string]string
	CatalogueOnly bool
	EffortErr     error
	Efforts       []Effort

	CheckAccount    func(ctx context.Context, asked Account) error
	Accounts        []Account
	CheckConnection func(vendor, connection string) error
	OwnKey          bool
	AccountsFixed   bool
	Balances        map[string]launch.Balance
	Balanced        []string
}

// Effort is one effort a Chooser asked the models about.
type Effort struct {
	Cmd, Model, Level string
}

// Account is one account a Chooser asked to check. An empty Host is this machine.
type Account struct {
	Host, Vendor, Name string
}

// Needs returns what a launch.Chooser needs to work in the world, with cmd as the default command.
func (w *World) Needs(cmd string) launch.Needs {
	return launch.Needs{
		Agents:     agents{w},
		Vendors:    vendors{w},
		Models:     models{w},
		Accounts:   accounts{w},
		DefaultCmd: cmd,
		Log:        slog.New(slog.DiscardHandler),
	}
}

func (w *World) vendorOf(asked, model, cmd string) string {
	program, _, _ := strings.Cut(cmd, " ")
	return cmp.Or(asked, w.Catalogue[model], w.Commands[program])
}

type agents struct{ world *World }

func (a agents) InUse() string {
	return a.world.DefaultAgent
}

func (a agents) Profile(name string) (launch.Profile, bool) {
	profile, known := a.world.Profiles[name]
	return profile, known
}

type vendors struct{ world *World }

func (v vendors) Resolve(_ context.Context, vendor, model, cmd string) (string, error) {
	v.world.Resolved = append(v.world.Resolved, vendor)
	if v.world.Unresolved != nil {
		return "", v.world.Unresolved
	}
	return v.world.vendorOf(vendor, model, cmd), nil
}

func (v vendors) Expected(vendor, model, cmd string) string {
	return v.world.vendorOf(vendor, model, cmd)
}

func (v vendors) Installed(vendor string) bool {
	return !slices.Contains(v.world.Missing, vendor)
}

func (v vendors) Enabled(vendor string) (bool, error) {
	return !slices.Contains(v.world.Disabled, vendor), v.world.ConfigErr
}

func (v vendors) Down(vendor string) bool {
	return slices.Contains(v.world.Down, vendor)
}

type models struct{ world *World }

func (m models) Check(_ context.Context, vendor, model string) error {
	if m.world.Catalogue == nil {
		return nil
	}
	owner, known := m.world.Catalogue[model]
	if !known {
		return fmt.Errorf("%w: %q", errUnknownModel, model)
	}
	if vendor != "" && owner != "" && vendor != owner {
		return fmt.Errorf("%w: %q belongs to %q, not %q", errOtherVendor, model, owner, vendor)
	}
	return nil
}

func (m models) CheckEffort(_ context.Context, cmd, model, effort string) error {
	m.world.Efforts = append(m.world.Efforts, Effort{Cmd: cmd, Model: model, Level: effort})
	return m.world.EffortErr
}

func (m models) Default() string {
	return m.world.DaemonModel
}

func (m models) VendorDefault(vendor string) string {
	return m.world.VendorModels[vendor]
}

func (m models) CatalogOnly() bool {
	return m.world.CatalogueOnly
}

type accounts struct{ world *World }

func (a accounts) Check(ctx context.Context, host, vendor, account string) error {
	asked := Account{Host: host, Vendor: vendor, Name: account}
	a.world.Accounts = append(a.world.Accounts, asked)
	if a.world.CheckAccount == nil {
		return nil
	}
	return a.world.CheckAccount(ctx, asked)
}

func (a accounts) CheckConnection(_ context.Context, vendor, connection string) error {
	if a.world.CheckConnection == nil {
		return nil
	}
	return a.world.CheckConnection(vendor, connection)
}

func (a accounts) CallerHasOwnKey(context.Context, string) bool {
	return a.world.OwnKey
}

func (a accounts) MaySwitch() bool {
	return !a.world.AccountsFixed
}

func (a accounts) Balance(_ context.Context, vendor, planned string) launch.Balance {
	a.world.Balanced = append(a.world.Balanced, planned)
	return a.world.Balances[vendor]
}
