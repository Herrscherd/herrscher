package host

import (
	"context"
	"io"
	"log/slog"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/backends"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/connection/launchenv"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
	"github.com/Herrscherd/herrscher/core/usage"
)

type launchAssembly struct {
	messages       *clitext.Messages
	store          *state.State
	agents         *agent.Store
	models         *modelcatalog.Discovery
	placer         hostPlacer
	connections    *connection.Directory
	backendEnabled func(vendor string) (bool, error)
	outage         launchenv.Outage
	fallback       *accountFallback
	defaultCmd     string
	warnings       io.Writer
}

func newLaunchChooser(assembly launchAssembly) *launch.Chooser {
	log := operatorLogger(assembly.warnings)
	return launch.New(launch.Needs{
		Agents:  launchAgents{store: assembly.agents, log: log},
		Vendors: launchVendors{models: assembly.models, enabled: assembly.backendEnabled, outage: assembly.outage},
		Models:  launchModels{models: assembly.models},
		Accounts: launchAccounts{
			messages:    assembly.messages,
			store:       assembly.store,
			placer:      assembly.placer,
			connections: assembly.connections,
			fallback:    assembly.fallback,
		},
		DefaultCmd: assembly.defaultCmd,
		Log:        log,
	})
}

type launchAgents struct {
	store *agent.Store
	log   *slog.Logger
}

func (a launchAgents) InUse() string {
	return agent.DefaultInUse(a.store, a.log)
}

func (a launchAgents) Profile(name string) (launch.Profile, bool) {
	found, ok := a.store.Get(name)
	if !ok {
		return launch.Profile{}, false
	}
	return launch.Profile{
		Vendor:         found.Backend,
		Model:          found.Model,
		Account:        found.Account,
		FallbackModel:  found.FallbackModel,
		FallbackVendor: found.FallbackVendor,
		KeepsAccount:   found.AccountFallback == agent.SwitchOff,
	}, true
}

type launchVendors struct {
	models  *modelcatalog.Discovery
	enabled func(vendor string) (bool, error)
	outage  launchenv.Outage
}

func (v launchVendors) Resolve(ctx context.Context, vendor, model, cmd string) (string, error) {
	return installedBackends(v.models).KindOnceListed(ctx, backends.Wish{Vendor: vendor, Model: model, Cmd: cmd})
}

func (v launchVendors) Expected(vendor, model, cmd string) string {
	expected, err := installedBackends(v.models).Kind(backends.Wish{Vendor: vendor, Model: model, Cmd: cmd})
	if err != nil {
		return vendor
	}
	return expected
}

func (launchVendors) Installed(vendor string) bool {
	_, installed := declaration.Of(vendor)
	return installed
}

func (v launchVendors) Enabled(vendor string) (bool, error) {
	return v.enabled(vendor)
}

func (v launchVendors) Down(vendor string) bool {
	return v.outage.Down(vendor)
}

type launchModels struct {
	models *modelcatalog.Discovery
}

func (m launchModels) Check(ctx context.Context, vendor, model string) error {
	return m.models.CheckChoice(ctx, contracts.Default.Backends(), vendor, model)
}

func (m launchModels) CheckEffort(ctx context.Context, cmd, model, effort string) error {
	return m.models.CheckEffort(ctx, contracts.Default.Backends(), cmd, model, effort)
}

func (launchModels) Default() string {
	return envx.Getenv(modelcatalog.EnvDefaultModel)
}

func (launchModels) VendorDefault(vendor string) string {
	return envx.Getenv(modelcatalog.VendorDefaultModelEnv(vendor))
}

func (launchModels) CatalogOnly() bool {
	return modelcatalog.ResolvePolicy(envx.Getenv) == contracts.PolicyGatewayOnly
}

type launchAccounts struct {
	messages    *clitext.Messages
	store       *state.State
	placer      hostPlacer
	connections *connection.Directory
	fallback    *accountFallback
}

func (a launchAccounts) Check(ctx context.Context, host, vendor, account string) error {
	if host == "" {
		return localProfiles(a.messages).Check(vendor, account)
	}
	return a.placer.CheckAccount(ctx, host, vendor, account)
}

func (a launchAccounts) CheckConnection(ctx context.Context, vendor, connID string) error {
	return a.connections.Admit(ctx, vendor, connID)
}

func (a launchAccounts) MaySwitch() bool {
	return a.fallback != nil
}

func (a launchAccounts) CallerHasOwnKey(ctx context.Context, vendor string) bool {
	actor, err := a.store.ActorOfPrincipal(contracts.PrincipalFrom(ctx))
	return err == nil && actor.Linked() && a.fallback.TokenConnection(ctx, actor.Person, vendor)
}

func (a launchAccounts) Balance(ctx context.Context, vendor, planned string) launch.Balance {
	choice := a.fallback.Balance(ctx, vendor, planned)
	return launch.Balance{Outcome: launchOutcome(choice.Outcome), From: choice.From, To: choice.To}
}

func launchOutcome(outcome usage.ChoiceOutcome) launch.Outcome {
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
