package host

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"runtime/debug"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/health"
	"github.com/Herrscherd/herrscher/core/keyproxy"
	"github.com/Herrscherd/herrscher/core/localized"

	"github.com/Herrscherd/herrscher/core/internal/connection/hosted"
	"github.com/Herrscherd/herrscher/core/internal/healthcheck"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
	"github.com/Herrscherd/herrscher/core/internal/session/compaction"
	"github.com/Herrscherd/herrscher/core/internal/session/signinwait"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/accountview"
)

var errHealthNotReady = localized.NewSentinel(clitext.HostFaultHealthNotReady, "health probes not ready")

type healthSources struct {
	messages   *clitext.Messages
	instanceID string
	ignored    []config.IgnoredValue
	keys       *keyproxy.Proxy
	gateways   []Deps
	forges     []connectors.ForgeConnection
	selfTools  func() health.SelfTools
	interfaces func() []healthcheck.RejectedInterface
	connectors *hosted.Families
	compaction *compaction.Policy
	turnWaits  *signinwait.Failures
	store      *state.State
}

func (s healthSources) waitingSession(vendor string, account contracts.ProfileName, isDefault bool) *health.WaitingSession {
	if s.store == nil {
		return nil
	}
	return accountview.Waiting(s.turnWaits, s.store.SnapshotSessions(), vendor, string(account), isDefault)
}

func (options Options) healthNeeds(src healthSources) healthcheck.Needs {
	return healthcheck.Needs{
		Now:            time.Now,
		Daemon:         servedDaemon(options.Runtime, src.instanceID),
		ConfigIgnored:  ignoredConfigFacts(src.ignored),
		Keys:           checkedKeys(src.keys),
		LiveGateways:   kindsOf(src.gateways),
		Accounts:       accountsToCheck(src.messages),
		BackendEnabled: options.backendEnabled(),
		Language:       options.configuredLanguage(),
		Models: func(vendor string, access contracts.ProbeAccess) contracts.ProbeAccess {
			return options.Models.ProbeAccess(contracts.Default.Backends(), vendor, access)
		},
		Forges:    checkedForges(src.forges),
		SelfTools: src.selfTools,
		AskSelfTools: func(ctx context.Context) (int, error) {
			return askSelfToolsServer(ctx, daemonlink.CommandPath(options.Runtime, src.instanceID))
		},
		Interfaces:     src.interfaces,
		RTK:            measuredRTK,
		Connectors:     checkedConnectors(src.connectors),
		RemoteMemory:   options.askedRemoteMemory(),
		Compactors:     src.compaction.Stack(),
		Compactions:    func() healthcheck.CompactionHistory { return lastCompactions(options.ledger) },
		WaitingSession: src.waitingSession,
	}
}

type healthSource struct {
	suite *healthcheck.Suite
}

func (s *healthSource) bind(suite *healthcheck.Suite) {
	s.suite = suite
}

func (s *healthSource) check(ctx context.Context, request healthcheck.Request) (health.Snapshot, error) {
	if s == nil || s.suite == nil {
		return health.Snapshot{}, errHealthNotReady
	}
	return s.suite.Run(ctx, request), nil
}

func servedDaemon(layout runtimedir.Layout, instanceID string) health.Daemon {
	return health.Daemon{PID: os.Getpid(), Started: time.Now(), Socket: daemonlink.CommandPath(layout, instanceID), Version: daemonVersion()}
}

func daemonVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Version == "" {
		return "(devel)"
	}
	return info.Main.Version
}

func checkedKeys(keys *keyproxy.Proxy) func(time.Time) healthcheck.KeyProxy {
	if keys == nil {
		return nil
	}
	return func(now time.Time) healthcheck.KeyProxy {
		pools := keys.Pools(now)
		checked := healthcheck.KeyProxy{Listen: keys.Listen(), Pools: make([]healthcheck.KeyPool, 0, len(pools))}
		for _, pool := range pools {
			checked.Pools = append(checked.Pools, healthcheck.KeyPool{
				Provider:   pool.Provider,
				Overloaded: pool.Overloaded(),
				Pool:       health.Pool{Keys: pool.Keys, Usable: pool.Usable, LastStatus: pool.LastStatus, CoolingFor: pool.CoolingFor},
			})
		}
		return checked
	}
}

func checkedForges(connections []connectors.ForgeConnection) []healthcheck.Forge {
	forges := make([]healthcheck.Forge, 0, len(connections))
	for _, connection := range connections {
		forges = append(forges, healthcheck.Forge{Name: connection.Name, Host: connection.Host, Credentials: connection.Credentials})
	}
	return forges
}

func checkedConnectors(families *hosted.Families) []healthcheck.Connector {
	services := families.Services()
	checked := make([]healthcheck.Connector, 0, len(services))
	for index := range services {
		checked = append(checked, checkedConnector(services[index]))
	}
	return checked
}

func checkedConnector(service connectors.Service) healthcheck.Connector {
	return healthcheck.Connector{
		Family: service.Catalog().Family(),
		Connected: func() (int, error) {
			connected, err := service.Catalog().Load()
			return len(connected), err
		},
		Tool: service.Tool,
	}
}

type checkedAccounts struct {
	store accounts.Store
	run   accounts.Runner
}

func accountsToCheck(messages *clitext.Messages) checkedAccounts {
	store, err := accountStore(messages, "")
	if err != nil {
		slog.Warn("health: account store unavailable", "err", err)
	}
	return checkedAccounts{store: store, run: accounts.OSRunner}
}

func (a checkedAccounts) List() ([]healthcheck.Account, error) {
	profiles, err := a.store.List()
	listed := make([]healthcheck.Account, 0, len(profiles))
	for _, profile := range profiles {
		listed = append(listed, healthcheck.Account{Vendor: profile.Vendor, Name: contracts.ProfileName(profile.Name), Dir: profile.Dir, Default: profile.Default})
	}
	return listed, err
}

func (a checkedAccounts) Login(ctx context.Context, vendor string, env map[string]string) (healthcheck.Login, error) {
	status, err := accounts.Status(ctx, a.run, vendor, env)
	switch {
	case errors.Is(err, accounts.ErrNoStatusCheck):
		return healthcheck.LoginUnknown, nil
	case err != nil:
		return healthcheck.LoginUnknown, err
	case status.Connected:
		return healthcheck.LoggedIn, nil
	}
	return healthcheck.LoggedOut, nil
}

func (checkedAccounts) SignInCommand(ctx context.Context, vendor string, account contracts.ProfileName) (string, error) {
	if account != "" {
		return accounts.AddCommand(vendor, account), nil
	}
	command, err := accounts.LoginCommand(ctx, vendor)
	if err != nil {
		return "", err
	}
	return command.String(), nil
}
