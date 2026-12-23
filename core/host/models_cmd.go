package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/Herrscherd/herrscher/core/cli"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/envx"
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
	Vendor          string   `json:"vendor"`
}

func modelsListJSON(entries []CatalogEntry, logins []pendingLogin) (string, error) {
	models := make([]modelJSON, 0, len(entries))
	for idx := range entries {
		entry := &entries[idx]
		efforts := entry.Efforts
		if efforts == nil {
			efforts = []string{}
		}
		models = append(models, modelJSON{
			ID: entry.ID, Label: entry.Label, Efforts: efforts,
			Route: string(entry.Route), InputPrice: entry.rates.input,
			OutputPrice: entry.rates.output, CacheReadPrice: entry.rates.cacheRead, CacheWritePrice: entry.rates.cacheWrite,
			ContextWindow: entry.ContextWindow, Hidden: entry.Hidden,
			Vendor: entry.Vendor,
		})
	}
	payload, err := json.Marshal(struct {
		Models    []modelJSON    `json:"models"`
		SignedOut []pendingLogin `json:"signedOut"`
	}{Models: models, SignedOut: logins})
	if err != nil {
		return "", err
	}
	return string(payload), nil
}

func modelsListText(cliMessages *clitext.Messages, lang i18n.Language, entries []CatalogEntry, logins []pendingLogin) string {
	if len(entries) == 0 && len(logins) == 0 {
		return replyText(cliMessages, lang).Text(clitext.HostModelsNone, nil)
	}
	var builder strings.Builder
	for idx := range entries {
		entry := &entries[idx]
		fmt.Fprintf(&builder, "%-32s %-24s %-8s %s\n", entry.ID, entry.Label, entry.Route, entry.Vendor)
		if entry.Hidden {
			builder.WriteString(replyText(cliMessages, lang).Text(clitext.HostModelsHidden, nil) + "\n")
		}
	}
	for _, login := range logins {
		writeVendorLine(&builder, login.Vendor, signedOutText(cliMessages, lang, login.Command))
	}
	return strings.TrimRight(builder.String(), "\n")
}

func modelsRefreshText(cliMessages *clitext.Messages, lang i18n.Language, outcomes []discoveryOutcome) string {
	if len(outcomes) == 0 {
		return replyText(cliMessages, lang).Text(clitext.HostModelsRefreshNone, nil)
	}
	var builder strings.Builder
	for _, outcome := range outcomes {
		writeVendorLine(&builder, outcome.Vendor, outcomeSummary(cliMessages, lang, outcome))
	}
	return strings.TrimRight(builder.String(), "\n")
}

func writeVendorLine(builder *strings.Builder, vendor, text string) {
	fmt.Fprintf(builder, "%-12s %s\n", vendor, text)
}

func signedOutText(cliMessages *clitext.Messages, lang i18n.Language, command string) string {
	return replyText(cliMessages, lang).Text(clitext.HostModelsSignedOut, clitext.Params{clitext.ParamCommand: command})
}

func outcomeSummary(cliMessages *clitext.Messages, lang i18n.Language, outcome discoveryOutcome) string {
	switch {
	case outcome.Refreshed:
		return replyText(cliMessages, lang).Text(clitext.HostModelsDiscovered, clitext.Params{clitext.ParamCount: outcome.Count})
	case outcome.SignedOut && outcome.Login != "":
		return signedOutText(cliMessages, lang, outcome.Login)
	case outcome.SignedOut:
		return replyText(cliMessages, lang).Text(clitext.HostModelsSignedOutBare, nil)
	case outcome.Kept:
		return replyText(cliMessages, lang).Text(clitext.HostModelsDiscoveryKept, nil) + cliMessages.CauseDetail(i18n.Resolve(lang), outcome.Err)
	default:
		return replyText(cliMessages, lang).Text(clitext.HostModelsDiscoveryFailed, nil) + cliMessages.CauseDetail(i18n.Resolve(lang), outcome.Err)
	}
}

func listCatalog(all bool, plugins []contracts.Plugin, policy contracts.RoutePolicy, sources Sources) []CatalogEntry {
	if all {
		return CatalogAll(plugins, policy, sources)
	}
	return Catalog(plugins, policy, sources)
}

func modelDiscoveryFor(messages *hostMessages, input contracts.Input) *ModelDiscovery {
	statePath := input.Get(modelsParamState)
	if statePath == "" {
		statePath = DefaultStatePath()
	}
	return newModelDiscovery(messages, statePath)
}

func refreshModels(ctx context.Context, cliMessages *clitext.Messages, lang i18n.Language, plugins []contracts.Plugin, models *ModelDiscovery) (string, error) {
	if err := models.prices.Refresh(ctx); err != nil {
		slog.Warn("price list not refreshed", "err", err)
	}
	outcomes, err := models.refresh(ctx, plugins, true)
	if err != nil {
		return "", err
	}
	return modelsRefreshText(cliMessages, lang, outcomes), nil
}

const (
	modelsFamily      = "models"
	modelsListName    = "list"
	modelsRefreshName = "refresh"
	modelsParamState  = "state"
	modelsParamAll    = "all"
	modelsResource    = contracts.Resource(modelsFamily)
)

func modelsFamilyNode(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource) (contracts.FamilyNode, error) {
	var failures []error
	node := contracts.Family(
		cli.TreeName(modelsFamily, &failures), contracts.RoleViewer,
		contracts.Leaf(cli.TreeName(modelsListName, &failures), contracts.EffectRead, func(_ context.Context, input contracts.Input) (contracts.Result, error) {
			plugins, policy, sources := contracts.Default.Backends(), ResolvePolicy(envx.Getenv), modelDiscoveryFor(messages, input).Sources()
			entries, logins := listCatalog(input.Bool(modelsParamAll), plugins, policy, sources), sources.pendingLogins(plugins, policy)
			if input.JSON {
				return cli.Data(modelsListJSON(entries, logins))
			}
			return contracts.DataResult(modelsListText(cliMessages, lang(), entries, logins)), nil
		}).Core(true).Sessions(contracts.SessionReads).
			ValueParam(modelsParamState, clitext.CmdParamModelsListState, false).
			Param(modelsParamAll, clitext.CmdParamModelsListAll, false),
		contracts.Leaf(cli.TreeName(modelsRefreshName, &failures), contracts.EffectWrite, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			ctx, cancel := context.WithTimeout(ctx, modelsRefreshLimit)
			defer cancel()
			return cli.Data(refreshModels(ctx, cliMessages, lang(), contracts.Default.Backends(), modelDiscoveryFor(messages, input)))
		}).Role(contracts.RoleOperator).Access(modelsResource).Bound(modelsRefreshLimit).
			ValueParam(modelsParamState, clitext.CmdParamModelsRefreshState, false),
	)
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}
