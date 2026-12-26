package host

import (
	"context"
	"io"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/agentcmd"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

type agentHost struct {
	messages *clitext.Messages
	lang     languageSource
	warnings io.Writer
	store    *state.State
	agents   *agent.Store
	voices   *agent.Directory
	models   *modelcatalog.Discovery
	gateways []string
}

func mountAgents(ctx context.Context, reg *cli.Registry, host agentHost) error {
	return agentcmd.Mount(reg, agentcmd.Needs{
		Messages: host.messages,
		Language: host.lang,
		Agents: agent.NewRoster(agent.RosterNeeds{
			Store:          host.agents,
			Voices:         host.voices,
			Gateways:       func() []string { return host.gateways },
			KnowsHost:      host.knowsHost,
			FallbackVendor: func(modelID string) (string, error) { return host.fallbackVendor(ctx, modelID) },
			SessionsOf:     host.sessionsOf,
			SoulSessionsOf: host.soulSessionsOf,
			Log:            operatorLogger(host.warnings),
		}),
	})
}

func (h agentHost) knowsHost(name string) bool {
	if name == fleet.Local {
		return true
	}
	_, known := h.store.FindHost(name)
	return known
}

func (h agentHost) fallbackVendor(ctx context.Context, modelID string) (string, error) {
	vendor, err := h.models.VendorOf(ctx, contracts.Default.Backends(), modelID)
	if err != nil {
		return "", err
	}
	return vendor, h.models.CheckChoice(ctx, contracts.Default.Backends(), vendor, modelID)
}

func (h agentHost) sessionsOf(agentName string) []string {
	var names []string
	sessions := h.store.SnapshotSessions()
	for index := range sessions {
		if sessions[index].Agent == agentName {
			names = append(names, sessions[index].Name)
		}
	}
	return names
}

func (h agentHost) soulSessionsOf(ctx context.Context, agentName, fingerprint string) []agent.SoulSession {
	var stale []agent.SoulSession
	sessions := h.store.SnapshotSessions()
	for index := range sessions {
		session := &sessions[index]
		if session.Agent != agentName || session.Archived || session.SoulFingerprint == "" || session.SoulFingerprint == fingerprint {
			continue
		}
		if !listedForCaller(ctx, h.store, session.Name) {
			continue
		}
		stale = append(stale, agent.SoulSession{Name: session.Name, Title: sessionTitleOrName(session)})
	}
	return stale
}

func sessionTitleOrName(session *state.Session) string {
	if session.Title != "" {
		return session.Title
	}
	return session.Name
}
