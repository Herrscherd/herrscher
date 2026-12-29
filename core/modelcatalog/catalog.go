package modelcatalog

import (
	"errors"
	"log/slog"
	"sort"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/declaration"
)

// Entry is an offered model plus the backend that serves it. The
// vendor is never shown to the user: it lets the host know which plugin to
// instantiate once the model is chosen.
type Entry struct {
	contracts.ModelSpec

	Vendor   string
	Maker    string
	Access   string
	Rates    Rates
	HiddenBy HiddenBy
}

// HiddenBy names who hid a model from the selector.
type HiddenBy string

const (
	// HiddenByVendor marks a model the backend itself declares hidden.
	HiddenByVendor HiddenBy = "vendor"
	// HiddenByUser marks a model the operator hid through the hidden-models setting.
	HiddenByUser HiddenBy = "user"
)

// Offered lists the models the registered backends were last found to serve,
// under the route policy and without the hidden ones. It reads the given
// sources only and never instantiates a backend, which is what lets the app
// populate its selector before any session exists.
//
// No model is written in the code, so a wrong answer of one vendor never stops
// the daemon: an invalid list is discarded, and an ID two backends serve goes
// to the first registered one.
func Offered(plugins []plugin.Plugin, policy contracts.RoutePolicy, sources Sources) []Entry {
	return withoutHidden(buildCatalog(plugins, policy, sources, contracts.SelectableModels), sources.hidden)
}

// Known is Offered that keeps the hidden models, each marked Hidden, since they still resolve.
func Known(plugins []plugin.Plugin, policy contracts.RoutePolicy, sources Sources) []Entry {
	return buildCatalog(plugins, policy, sources, contracts.FilterModels)
}

type modelView func(models []contracts.ModelSpec, policy contracts.RoutePolicy) []contracts.ModelSpec

func buildCatalog(plugins []plugin.Plugin, policy contracts.RoutePolicy, sources Sources, view modelView) []Entry {
	owner := make(map[string]string)
	out := []Entry{}
	for idx := range plugins {
		registered := &plugins[idx]
		kind := registered.Manifest.Kind
		offered := view(servedModels(kind, policy, sources, owner), policy)
		declared := checkDeclaration(registered, offered, sources.notices)
		for position := range offered {
			entry := sources.entryOf(kind, declared.textsOf(offered[position]))
			entry.Maker = declared.maker
			entry.Access = declared.access
			out = append(out, entry)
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

type checkedDeclaration struct {
	maker, access string
	textsValid    bool
}

func checkDeclaration(registered *plugin.Plugin, models []contracts.ModelSpec, notices *onceNotices) checkedDeclaration {
	kind := registered.Manifest.Kind
	checked := checkedDeclaration{textsValid: true}
	if facts, err := declaration.ReadManifestFacts(registered.Manifest); err != nil {
		if notices.first("facts " + kind + " " + err.Error()) {
			slog.Warn("backend maker or access rejected, not served", "vendor", kind, "err", err)
		}
	} else {
		checked.maker = facts.Maker
		checked.access = facts.Access
	}
	if err := plugin.ValidateModelTexts(registered.Catalog, models); err != nil {
		checked.textsValid = false
		if notices.first("texts " + kind + " " + err.Error()) {
			slog.Warn("model descriptions rejected, not served", "vendor", kind, "err", err)
		}
	}
	return checked
}

func (c checkedDeclaration) textsOf(model contracts.ModelSpec) contracts.ModelSpec {
	if !c.textsValid {
		model.Description = ""
		model.Role = ""
	}
	return model
}

func (s Sources) entryOf(kind string, model contracts.ModelSpec) Entry {
	entry := Entry{Vendor: kind, ModelSpec: model}
	entry.HiddenBy = s.hiddenBy(model)
	entry.Hidden = entry.HiddenBy != ""
	listed, ok := s.priceOf(model)
	if !ok {
		return entry
	}
	if entry.ContextWindow == 0 {
		entry.ContextWindow = listed.Window
	}
	if model.Route != contracts.RouteGateway {
		entry.Rates = listed.Rates
	}
	return entry
}

func (s Sources) hiddenBy(model contracts.ModelSpec) HiddenBy {
	switch {
	case model.Hidden:
		return HiddenByVendor
	case s.hidden[model.ID]:
		return HiddenByUser
	}
	return ""
}

func (s Sources) priceOf(model contracts.ModelSpec) (Price, bool) {
	if s.price == nil {
		return Price{}, false
	}
	if listed, ok := s.price(model.ID); ok {
		return listed, true
	}
	return s.price(model.Arg)
}

func withoutHidden(entries []Entry, hidden map[string]bool) []Entry {
	kept := entries[:0]
	for idx := range entries {
		if !hidden[entries[idx].ID] {
			kept = append(kept, entries[idx])
		}
	}
	return kept
}

// Lookup resolves a model ID to its catalog entry, under the given
// policy. A model the policy excludes is NOT FOUND, not merely hidden: a
// persisted session naming it fails to resume, which is the intended
// behavior when a public build inherits internal state.
func Lookup(plugins []plugin.Plugin, policy contracts.RoutePolicy, sources Sources, modelID string) (Entry, error) {
	entry, err := lookup(plugins, policy, sources, modelID)
	if err != nil {
		return Entry{}, err
	}
	if entry.Hidden {
		slog.Warn("model hidden from the selector, resolved as requested", "model", entry.ID, "vendor", entry.Vendor)
	}
	return entry, nil
}

func lookup(plugins []plugin.Plugin, policy contracts.RoutePolicy, sources Sources, modelID string) (Entry, error) {
	entry, err := find(Known(plugins, policy, sources), policy, modelID)
	if unknown, ok := errors.AsType[*UnknownModelError](err); ok {
		unknown.Logins = sources.PendingLogins(plugins, policy)
	}
	return entry, err
}

func find(entries []Entry, policy contracts.RoutePolicy, modelID string) (Entry, error) {
	for idx := range entries {
		if entries[idx].ID == modelID {
			return entries[idx], nil
		}
	}
	name := string(policy)
	if name == "" {
		name = "all"
	}
	return Entry{}, &UnknownModelError{Model: modelID, Policy: name}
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
	models, err := plugin.PrepareDiscovered(kind, sources.discovered.modelsOf(kind))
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
