// Package launchview gives the agents, the installed backends, their models and the accounts as a launch chooses among them.
package launchview

import (
	"context"
	"log/slog"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/backends"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/connection/launchenv"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

// Agents reads the agents of Store. Log takes the default agent that could not be read.
type Agents struct {
	Store *agent.Store
	Log   *slog.Logger
}

// InUse returns the default agent, empty when there is none to launch with.
func (a Agents) InUse() string {
	return agent.DefaultInUse(a.Store, a.Log)
}

// Profile returns what the agent named name asks for at launch.
func (a Agents) Profile(name string) (launch.Profile, bool) {
	found, ok := a.Store.Get(name)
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

// Vendors chooses among the backends Chooser returns. Configured reports whether the configuration lets a vendor serve, and Outage which ones do not answer.
type Vendors struct {
	Chooser    func() backends.Chooser
	Configured func(vendor string) (bool, error)
	Outage     launchenv.Outage
}

// Resolve returns the backend that serves the asked vendor, model or command, once the models are listed.
func (v Vendors) Resolve(ctx context.Context, vendor, model, cmd string) (string, error) {
	return v.Chooser().KindOnceListed(ctx, backends.Wish{Vendor: vendor, Model: model, Cmd: cmd})
}

// Expected returns the backend that would serve the wish from what is known now, or vendor when none is.
func (v Vendors) Expected(vendor, model, cmd string) string {
	expected, err := v.Chooser().Kind(backends.Wish{Vendor: vendor, Model: model, Cmd: cmd})
	if err != nil {
		return vendor
	}
	return expected
}

// Installed reports whether a plugin declares vendor.
func (Vendors) Installed(vendor string) bool {
	_, installed := declaration.Of(vendor)
	return installed
}

// Enabled reports whether the configuration lets vendor serve.
func (v Vendors) Enabled(vendor string) (bool, error) {
	return v.Configured(vendor)
}

// Down reports whether vendor stopped answering.
func (v Vendors) Down(vendor string) bool {
	return v.Outage.Down(vendor)
}

// Models checks a choice of model against what the backends Installed returns list.
type Models struct {
	Catalog   *modelcatalog.Discovery
	Installed func() []plugin.Plugin
}

// Check refuses a model that vendor does not serve.
func (m Models) Check(ctx context.Context, vendor, model string) error {
	return m.Catalog.CheckChoice(ctx, m.Installed(), vendor, model)
}

// CheckEffort refuses an effort that model does not take, or that cmd already sets.
func (m Models) CheckEffort(ctx context.Context, cmd, model, effort string) error {
	return m.Catalog.CheckEffort(ctx, m.Installed(), cmd, model, effort)
}

// Default returns the model the operator chose for every session.
func (Models) Default() string {
	return envx.Getenv(modelcatalog.EnvDefaultModel)
}

// VendorDefault returns the model the operator chose for the sessions of vendor.
func (Models) VendorDefault(vendor string) string {
	return envx.Getenv(modelcatalog.VendorDefaultModelEnv(vendor))
}

// CatalogOnly reports whether only the models of the catalogue may be used.
func (Models) CatalogOnly() bool {
	return modelcatalog.ResolvePolicy(envx.Getenv) == contracts.PolicyGatewayOnly
}
