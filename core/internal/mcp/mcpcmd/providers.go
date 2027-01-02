package mcpcmd

import (
	"context"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declaration"
)

const (
	scopeWorktree = "worktree"
	stateCurrent  = "current"
	stateStale    = "stale"
	stateConsent  = "consent"
	stateFailed   = "failed"
)

// ProviderState is how far a provider file is from what the sessions of this machine would write, in increasing severity.
type ProviderState int

// The states of a provider file, from the one that needs nothing to the one that needs the operator most.
const (
	ProviderCurrent ProviderState = iota + 1
	ProviderStale
	ProviderConsent
	ProviderFailed
)

// ProviderLook is the state of one provider file as seen by one session of the engine Kind.
type ProviderLook struct {
	Kind    string
	Tracked bool
	State   ProviderState
}

type providerRow struct {
	Provider string `json:"provider"`
	Name     string `json:"name"`
	File     string `json:"file"`
	Section  string `json:"section"`
	Scope    string `json:"scope"`
	Tracked  bool   `json:"tracked"`
	State    string `json:"state"`
}

func (c commands) providers(name command.Name) command.LeafNode {
	return ownerDecides(command.Leaf(name, contracts.EffectRead, func(ctx context.Context, _ command.Input) (contracts.Result, error) {
		engines := c.Engines()
		rows := providerRows(engines, c.providerLooks(ctx, engines))
		text := c.text()
		return cli.Rendered(rows, func(*clitext.Messages, i18n.Language) (string, error) {
			return providersText(text, rows), nil
		}), nil
	}))
}

func (c commands) providerLooks(ctx context.Context, engines []declaration.MCPEngine) []ProviderLook {
	if c.Providers == nil {
		return nil
	}
	return c.Providers(ctx, worktreeOf(engines))
}

func worktreeOf(engines []declaration.MCPEngine) func(kind string) (string, bool) {
	return func(kind string) (string, bool) {
		for idx := range engines {
			if engines[idx].Kind == kind && engines[idx].Files.Worktree != "" {
				return engines[idx].Files.Worktree, true
			}
		}
		return "", false
	}
}

func providerRows(engines []declaration.MCPEngine, looks []ProviderLook) []providerRow {
	rows := make([]providerRow, 0, len(engines))
	for idx := range engines {
		engine := engines[idx]
		if engine.Files.Worktree == "" {
			continue
		}
		state, tracked := aggregate(engine.Kind, looks)
		rows = append(rows, providerRow{
			Provider: engine.Kind,
			Name:     engine.DisplayName,
			File:     engine.Files.Worktree,
			Section:  engine.Files.Section,
			Scope:    scopeWorktree,
			Tracked:  tracked,
			State:    stateName(state),
		})
	}
	slices.SortFunc(rows, func(a, b providerRow) int { return strings.Compare(a.Provider, b.Provider) })
	return rows
}

func aggregate(kind string, looks []ProviderLook) (ProviderState, bool) {
	state, tracked := ProviderCurrent, false
	for idx := range looks {
		if looks[idx].Kind != kind {
			continue
		}
		state = max(state, looks[idx].State)
		tracked = tracked || looks[idx].Tracked
	}
	return state, tracked
}

func stateName(state ProviderState) string {
	switch state {
	case ProviderStale:
		return stateStale
	case ProviderConsent:
		return stateConsent
	case ProviderFailed:
		return stateFailed
	case ProviderCurrent:
	}
	return stateCurrent
}

func stateKey(state string) clitext.Key {
	switch state {
	case stateStale:
		return clitext.MCPProvidersStaleState
	case stateConsent:
		return clitext.MCPProvidersConsentState
	case stateFailed:
		return clitext.MCPProvidersFailedState
	default:
		return clitext.MCPProvidersCurrentState
	}
}

func providersText(text *clitext.Translator, rows []providerRow) string {
	if len(rows) == 0 {
		return text.Text(clitext.MCPProvidersNone, nil)
	}
	lines := make([]string, 0, len(rows))
	for idx := range rows {
		row := rows[idx]
		line := text.Text(clitext.MCPProvidersLine, clitext.Params{
			clitext.ParamName:  row.Name,
			clitext.ParamLabel: row.File,
			clitext.ParamState: text.Text(stateKey(row.State), nil),
		})
		if row.Tracked {
			line += " " + text.Text(clitext.MCPProvidersTracked, nil)
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}
