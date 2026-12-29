// Package modelcmd declares the commands that list the models and ask the backends for them.
package modelcmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

type modelJSON struct {
	ID              string   `json:"id"`
	Label           string   `json:"label"`
	Efforts         []string `json:"efforts"`
	Route           string   `json:"route"`
	InputPrice      float64  `json:"inputPrice"`
	OutputPrice     float64  `json:"outputPrice"`
	CacheReadPrice  float64  `json:"cacheReadPrice"`
	CacheWritePrice float64  `json:"cacheWritePrice"`
	ContextWindow   int      `json:"contextWindow"`
	Hidden          bool     `json:"hidden"`
	HiddenBy        string   `json:"hiddenBy,omitempty"`
	Default         bool     `json:"default"`
	Vendor          string   `json:"vendor"`
	Maker           string   `json:"maker,omitempty"`
	Access          string   `json:"access,omitempty"`
	Description     string   `json:"description,omitempty"`
	Role            string   `json:"role,omitempty"`
}

type modelsListing struct {
	entries  []modelcatalog.Entry
	logins   []modelcatalog.PendingLogin
	messages *clitext.Messages
	lang     i18n.Language
}

func (l modelsListing) MarshalJSON() ([]byte, error) {
	entries, logins := l.entries, l.logins
	models := make([]modelJSON, 0, len(entries))
	for idx := range entries {
		entry := &entries[idx]
		efforts := entry.Efforts
		if efforts == nil {
			efforts = []string{}
		}
		models = append(models, modelJSON{
			ID: entry.ID, Label: entry.Label, Efforts: efforts,
			Route: string(entry.Route), InputPrice: entry.Rates.Input,
			OutputPrice: entry.Rates.Output, CacheReadPrice: entry.Rates.CacheRead, CacheWritePrice: entry.Rates.CacheWrite,
			ContextWindow: entry.ContextWindow, Hidden: entry.Hidden,
			HiddenBy: string(entry.HiddenBy), Default: entry.Default,
			Vendor: entry.Vendor, Maker: entry.Maker, Access: entry.Access,
			Description: l.text(entry.Description), Role: l.text(entry.Role),
		})
	}
	return json.Marshal(struct {
		Models    []modelJSON                 `json:"models"`
		SignedOut []modelcatalog.PendingLogin `json:"signedOut"`
	}{Models: models, SignedOut: logins})
}

func (l modelsListing) text(key string) string {
	if key == "" || l.messages == nil {
		return ""
	}
	return l.messages.For(l.lang).Text(clitext.ExternalKey(key), nil)
}

func (l modelsListing) RenderText(messages *clitext.Messages, lang i18n.Language) (string, error) {
	entries, logins := l.entries, l.logins
	if len(entries) == 0 && len(logins) == 0 {
		return messages.For(lang).Text(clitext.HostModelsNone, nil), nil
	}
	var builder strings.Builder
	for idx := range entries {
		entry := &entries[idx]
		fmt.Fprintf(&builder, "%-32s %-24s %-8s %s\n", entry.ID, entry.Label, entry.Route, entry.Vendor)
		if entry.Hidden {
			builder.WriteString(messages.For(lang).Text(clitext.HostModelsHidden, nil) + "\n")
		}
	}
	for _, login := range logins {
		writeVendorLine(&builder, login.Vendor, signedOutText(messages, lang, login.Command))
	}
	return strings.TrimRight(builder.String(), "\n"), nil
}

// RefreshText says how every vendor answered when it was asked for its models.
func RefreshText(messages *clitext.Messages, lang i18n.Language, outcomes []modelcatalog.Outcome) string {
	if len(outcomes) == 0 {
		return messages.For(lang).Text(clitext.HostModelsRefreshNone, nil)
	}
	var builder strings.Builder
	for _, outcome := range outcomes {
		writeVendorLine(&builder, outcome.Vendor, outcomeSummary(messages, lang, outcome))
	}
	return strings.TrimRight(builder.String(), "\n")
}

func writeVendorLine(builder *strings.Builder, vendor, text string) {
	fmt.Fprintf(builder, "%-12s %s\n", vendor, text)
}

func signedOutText(messages *clitext.Messages, lang i18n.Language, commandLine string) string {
	return messages.For(lang).Text(clitext.HostModelsSignedOut, clitext.Params{clitext.ParamCommand: commandLine})
}

func outcomeSummary(messages *clitext.Messages, lang i18n.Language, outcome modelcatalog.Outcome) string {
	switch {
	case outcome.Refreshed:
		return messages.For(lang).Text(clitext.HostModelsDiscovered, clitext.Params{clitext.ParamCount: outcome.Count})
	case outcome.SignedOut && outcome.Login != "":
		return signedOutText(messages, lang, outcome.Login)
	case outcome.SignedOut:
		return messages.For(lang).Text(clitext.HostModelsSignedOutBare, nil)
	case outcome.Kept:
		return messages.For(lang).Text(clitext.HostModelsDiscoveryKept, nil) + messages.CauseDetail(i18n.Resolve(lang), outcome.Err)
	default:
		return messages.For(lang).Text(clitext.HostModelsDiscoveryFailed, nil) + messages.CauseDetail(i18n.Resolve(lang), outcome.Err)
	}
}

func listCatalog(all bool, plugins []plugin.Plugin, policy contracts.RoutePolicy, sources modelcatalog.Sources) []modelcatalog.Entry {
	if all {
		return modelcatalog.Known(plugins, policy, sources)
	}
	return modelcatalog.Offered(plugins, policy, sources)
}

const (
	modelsFamily      = "models"
	modelsListName    = "list"
	modelsRefreshName = "refresh"
	modelsParamState  = "state"
	modelsParamAll    = "all"
	modelsResource    = contracts.Resource(modelsFamily)
)

// Needs is everything the model commands work with.
type Needs struct {
	Messages       *clitext.Messages
	Lang           func() i18n.Language
	DiscoveryAt    func(statePath string) *modelcatalog.Discovery
	RefreshLimit   time.Duration
	BackendEnabled func(vendor string) (bool, error)
}

// Family declares the commands that list the models and ask the backends for them.
func Family(needs Needs) (command.FamilyNode, error) {
	var failures []error
	node := command.Family(
		cli.TreeName(modelsFamily, &failures), contracts.RoleViewer,
		command.Leaf(cli.TreeName(modelsListName, &failures), contracts.EffectRead, needs.list).
			Core(true).Sessions(command.SessionReads).
			ValueParam(modelsParamState, clitext.CmdParamModelsListState, false).
			Param(modelsParamAll, clitext.CmdParamModelsListAll, false),
		command.Leaf(cli.TreeName(modelsRefreshName, &failures), contracts.EffectWrite, needs.refresh).
			Role(contracts.RoleOperator).Access(modelsResource).Bound(needs.RefreshLimit).
			ValueParam(modelsParamState, clitext.CmdParamModelsRefreshState, false),
	)
	if len(failures) > 0 {
		return command.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func (n Needs) list(_ context.Context, input command.Input) (contracts.Result, error) {
	plugins, err := n.enabledBackends()
	if err != nil {
		return contracts.Result{}, err
	}
	policy := modelcatalog.ResolvePolicy(envx.Getenv)
	sources := n.DiscoveryAt(input.Get(modelsParamState)).Sources()
	entries := listCatalog(input.Bool(modelsParamAll), plugins, policy, sources)
	return contracts.DataResult(modelsListing{entries: entries, logins: sources.PendingLogins(plugins, policy), messages: n.Messages, lang: n.Lang()}), nil
}

func (n Needs) refresh(ctx context.Context, input command.Input) (contracts.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, n.RefreshLimit)
	defer cancel()
	outcomes, err := n.DiscoveryAt(input.Get(modelsParamState)).Refresh(ctx, plugin.Default.Backends())
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(RefreshText(n.Messages, n.Lang(), outcomes)), nil
}

func (n Needs) enabledBackends() ([]plugin.Plugin, error) {
	plugins := plugin.Default.Backends()
	if n.BackendEnabled == nil {
		return plugins, nil
	}
	var enabled []plugin.Plugin
	for idx := range plugins {
		isEnabled, err := n.BackendEnabled(plugins[idx].Manifest.Kind)
		if err != nil {
			return nil, err
		}
		if isEnabled {
			enabled = append(enabled, plugins[idx])
		}
	}
	return enabled, nil
}
