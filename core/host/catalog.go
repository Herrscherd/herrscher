package host

import (
	"errors"
	"log/slog"
	"sort"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// CatalogEntry is an offered model plus the backend that serves it. The
// vendor is never shown to the user: it lets the host know which plugin to
// instantiate once the model is chosen.
type CatalogEntry struct {
	contracts.ModelSpec

	Vendor string
	rates  modelRates
}

// Catalog lists the models the registered backends were last found to serve,
// under the route policy and without the hidden ones. It reads the given
// sources only and never instantiates a backend, which is what lets the app
// populate its selector before any session exists.
//
// No model is written in the code, so a wrong answer of one vendor never stops
// the daemon: an invalid list is discarded, and an ID two backends serve goes
// to the first registered one.
func Catalog(plugins []contracts.Plugin, policy contracts.RoutePolicy, sources Sources) []CatalogEntry {
	return withoutHidden(buildCatalog(plugins, policy, sources, contracts.SelectableModels), sources.hidden)
}

// CatalogAll is Catalog that keeps the hidden models, each marked Hidden, since they still resolve.
func CatalogAll(plugins []contracts.Plugin, policy contracts.RoutePolicy, sources Sources) []CatalogEntry {
	return buildCatalog(plugins, policy, sources, contracts.FilterModels)
}

type modelView func(models []contracts.ModelSpec, policy contracts.RoutePolicy) []contracts.ModelSpec

func buildCatalog(plugins []contracts.Plugin, policy contracts.RoutePolicy, sources Sources, view modelView) []CatalogEntry {
	owner := make(map[string]string)
	out := []CatalogEntry{}
	for idx := range plugins {
		kind := plugins[idx].Manifest.Kind
		offered := view(servedModels(kind, policy, sources, owner), policy)
		for position := range offered {
			out = append(out, sources.entryOf(kind, offered[position]))
		}
	}
	sort.SliceStable(out, func(left, right int) bool {
		if out[left].Vendor != out[right].Vendor {
			return out[left].Vendor < out[right].Vendor
		}
		return out[left].ID < out[right].ID
	})
	return out
}

func (s Sources) entryOf(kind string, model contracts.ModelSpec) CatalogEntry {
	entry := CatalogEntry{Vendor: kind, ModelSpec: model}
	entry.Hidden = model.Hidden || s.hidden[model.ID]
	listed, ok := s.prices.Lookup(model.ID)
	if !ok {
		listed, ok = s.prices.Lookup(model.Arg)
	}
	if !ok {
		return entry
	}
	if entry.ContextWindow == 0 {
		entry.ContextWindow = listed.Window
	}
	if model.Route != contracts.RouteGateway {
		entry.rates = ratesPerUnit(listed)
	}
	return entry
}

func withoutHidden(entries []CatalogEntry, hidden map[string]bool) []CatalogEntry {
	kept := entries[:0]
	for idx := range entries {
		if !hidden[entries[idx].ID] {
			kept = append(kept, entries[idx])
		}
	}
	return kept
}

// LookupModel resolves a model ID to its catalog entry, under the given
// policy. A model the policy excludes is NOT FOUND, not merely hidden: a
// persisted session naming it fails to resume, which is the intended
// behavior when a public build inherits internal state.
func LookupModel(plugins []contracts.Plugin, policy contracts.RoutePolicy, sources Sources, modelID string) (CatalogEntry, error) {
	entry, err := lookupModel(plugins, policy, sources, modelID)
	if err != nil {
		return CatalogEntry{}, err
	}
	if entry.Hidden {
		slog.Warn("model hidden from the selector, resolved as requested", "model", entry.ID, "vendor", entry.Vendor)
	}
	return entry, nil
}

func lookupModel(plugins []contracts.Plugin, policy contracts.RoutePolicy, sources Sources, modelID string) (CatalogEntry, error) {
	entry, err := findModel(CatalogAll(plugins, policy, sources), policy, modelID)
	if unknown, ok := errors.AsType[*unknownModelError](err); ok {
		unknown.Logins = sources.pendingLogins(plugins, policy)
	}
	return entry, err
}

func findModel(entries []CatalogEntry, policy contracts.RoutePolicy, modelID string) (CatalogEntry, error) {
	for idx := range entries {
		if entries[idx].ID == modelID {
			return entries[idx], nil
		}
	}
	name := string(policy)
	if name == "" {
		name = "all"
	}
	return CatalogEntry{}, &unknownModelError{Model: modelID, Policy: name}
}

// EnvRoutePolicy selects which models are offered; EnvDefaultModel names the one
// a session gets when it creates without --model. Both are written by
// `herrscher setup` and read here, so the wizard and the daemon cannot drift.
const (
	EnvRoutePolicy  = "HERRSCHER_ROUTE_POLICY"
	EnvDefaultModel = "HERRSCHER_DEFAULT_MODEL"
)

// VendorDefaultModelEnv names the variable holding the default model of one vendor.
func VendorDefaultModelEnv(vendor string) string {
	return "HERRSCHER_DEFAULT_MODEL_" + strings.ToUpper(strings.ReplaceAll(vendor, "-", "_"))
}

// ResolvePolicy reads the route policy from the environment. Missing or
// unrecognized, it falls back to PolicyAll. This setting is set by the app when it launches the daemon, not by
// the user: hardening it into a fatal error would break a daemon started by
// hand.
func ResolvePolicy(getenv func(string) string) contracts.RoutePolicy {
	if getenv(EnvRoutePolicy) == string(contracts.PolicyGatewayOnly) {
		return contracts.PolicyGatewayOnly
	}
	return contracts.PolicyAll
}

func servedModels(kind string, policy contracts.RoutePolicy, sources Sources, owner map[string]string) []contracts.ModelSpec {
	models, err := contracts.PrepareDiscovered(kind, sources.discovered.modelsOf(kind))
	if err != nil {
		if sources.notices.first(err.Error()) {
			slog.Warn("cached models rejected", "vendor", kind, "err", err)
		}
		return nil
	}
	return claimModels(kind, contracts.FilterModels(models, policy), owner, sources.notices)
}

func claimModels(kind string, models []contracts.ModelSpec, owner map[string]string, notices *onceNotices) []contracts.ModelSpec {
	kept := make([]contracts.ModelSpec, 0, len(models))
	for idx := range models {
		model := models[idx]
		if other, taken := owner[model.ID]; taken {
			if notices.first(kind + " " + model.ID) {
				slog.Warn("discovered model ID is served by another backend, discarded", "vendor", kind, "model", model.ID, "owner", other)
			}
			continue
		}
		owner[model.ID] = kind
		kept = append(kept, model)
	}
	return kept
}
