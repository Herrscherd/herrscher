package host

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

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
	Source          string   `json:"source"`
}

func modelsListJSON(entries []CatalogEntry) (string, error) {
	models := make([]modelJSON, 0, len(entries))
	for idx := range entries {
		entry := &entries[idx]
		efforts := entry.Efforts
		if efforts == nil {
			efforts = []string{}
		}
		models = append(models, modelJSON{
			ID: entry.ID, Label: entry.Label, Efforts: efforts,
			Route: string(entry.Route), InputPrice: entry.InputPrice,
			OutputPrice: entry.OutputPrice, CacheReadPrice: entry.CacheReadPrice, CacheWritePrice: entry.CacheWritePrice,
			ContextWindow: entry.ContextWindow, Hidden: entry.Hidden,
			Vendor: entry.Vendor, Source: entry.Source,
		})
	}
	payload, err := json.Marshal(struct {
		Models []modelJSON `json:"models"`
	}{Models: models})
	if err != nil {
		return "", err
	}
	return string(payload), nil
}

func modelsListText(cliMessages *clitext.Messages, lang i18n.Language, entries []CatalogEntry) string {
	if len(entries) == 0 {
		return replyText(cliMessages, lang).Text(clitext.HostModelsNone, nil)
	}
	var builder strings.Builder
	for idx := range entries {
		entry := &entries[idx]
		fmt.Fprintf(&builder, "%-32s %-24s %-8s %-10s %s\n", entry.ID, entry.Label, entry.Route, entry.Source, entry.Vendor)
		if entry.Hidden {
			builder.WriteString(replyText(cliMessages, lang).Text(clitext.HostModelsHidden, nil) + "\n")
		}
	}
	return strings.TrimRight(builder.String(), "\n")
}

func modelsRefreshText(cliMessages *clitext.Messages, lang i18n.Language, outcomes []discoveryOutcome) string {
	if len(outcomes) == 0 {
		return replyText(cliMessages, lang).Text(clitext.HostModelsRefreshNone, nil)
	}
	var builder strings.Builder
	for _, outcome := range outcomes {
		fmt.Fprintf(&builder, "%-12s %s\n", outcome.Vendor, outcomeSummary(cliMessages, lang, outcome))
	}
	return strings.TrimRight(builder.String(), "\n")
}

func outcomeSummary(cliMessages *clitext.Messages, lang i18n.Language, outcome discoveryOutcome) string {
	switch {
	case outcome.Refreshed:
		return replyText(cliMessages, lang).Text(clitext.HostModelsDiscovered, clitext.Params{clitext.ParamCount: outcome.Count})
	case outcome.Kept:
		return replyText(cliMessages, lang).Text(clitext.HostModelsDiscoveryKept, nil) + cliMessages.CauseDetail(i18n.Resolve(lang), outcome.Err)
	default:
		return replyText(cliMessages, lang).Text(clitext.HostModelsDiscoveryStatic, nil) + cliMessages.CauseDetail(i18n.Resolve(lang), outcome.Err)
	}
}

func listCatalog(all bool, plugins []contracts.Plugin, policy contracts.RoutePolicy, sources Sources) ([]CatalogEntry, error) {
	if all {
		return CatalogAll(plugins, policy, sources)
	}
	return CatalogWith(plugins, policy, sources)
}

func modelDiscoveryFor(messages *hostMessages, input contracts.Input) *ModelDiscovery {
	statePath := input.Get("state")
	if statePath == "" {
		statePath = DefaultStatePath()
	}
	return newModelDiscovery(messages, statePath)
}

func refreshModels(ctx context.Context, cliMessages *clitext.Messages, lang i18n.Language, plugins []contracts.Plugin, models *ModelDiscovery) (string, error) {
	path := models.cachePath()
	cache, err := loadDiscoveryCache(models.messages, path)
	if err != nil {
		return "", err
	}
	next, outcomes := refreshDiscovery(ctx, plugins, cache, resolveDiscoverySettings(), time.Now(), true)
	if anyRefreshed(outcomes) {
		if err := persistRefreshed(ctx, models.messages, path, next, outcomes); err != nil {
			return "", err
		}
	}
	return modelsRefreshText(cliMessages, lang, outcomes), nil
}

// ModelsCommands returns the model catalog verbs.
func ModelsCommands(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource) ([]contracts.Cmd, error) {
	var decls cli.Declared
	decls.Add(contracts.New("models", "list").Reads().
		ValueParam("state", clitext.CmdParamModelsListState, false).
		Param("all", clitext.CmdParamModelsListAll, false).
		Help(clitext.CmdHelpModelsList).
		Do(func(_ context.Context, input contracts.Input) (contracts.Result, error) {
			entries, err := listCatalog(input.Bool("all"), contracts.Default.Backends(), ResolvePolicy(envx.Getenv), modelDiscoveryFor(messages, input).Sources())
			if err != nil {
				return contracts.Result{}, err
			}
			if input.JSON {
				return cli.Data(modelsListJSON(entries))
			}
			return contracts.DataResult(modelsListText(cliMessages, lang(), entries)), nil
		}))
	decls.Add(contracts.New("models", "refresh").Bound(modelsRefreshLimit).Access("models", contracts.LevelWrite).
		ValueParam("state", clitext.CmdParamModelsRefreshState, false).
		Help(clitext.CmdHelpModelsRefresh).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			ctx, cancel := context.WithTimeout(ctx, modelsRefreshLimit)
			defer cancel()
			return cli.Data(refreshModels(ctx, cliMessages, lang(), contracts.Default.Backends(), modelDiscoveryFor(messages, input)))
		}))
	return decls.Result()
}
