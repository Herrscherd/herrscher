package sessionstore

import (
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

// SessionOf returns recorded as the life cycle of the sessions knows it.
func SessionOf(recorded state.Session) lifecycle.Session {
	return lifecycle.Session{
		Name:            recorded.Name,
		Runtime:         launch.Runtime{Cmd: recorded.Cmd, Backend: recorded.Backend, Agent: recorded.Agent, Vendor: recorded.Vendor, Model: recorded.ModelID},
		Host:            recorded.Host,
		Project:         recorded.Project,
		Repository:      recorded.RepoName(),
		Folder:          recorded.Worktree,
		Directory:       recorded.Dir,
		Base:            recorded.Base,
		Scratch:         recorded.Scratch,
		Channel:         recorded.ChannelID,
		ChannelType:     recorded.Type,
		OwnsChannel:     recorded.Owned,
		Salons:          recorded.Conversation().Salons,
		OpenedAt:        recorded.GatewayOpenedAt,
		Account:         recorded.Account,
		Connection:      recorded.Connection,
		Language:        recorded.Language,
		Approvals:       recorded.Approvals,
		Owner:           lifecycle.Owner{Person: recorded.Person, Guest: recorded.Guest},
		Options:         optionsOf(recorded),
		ResumeToken:     recorded.ResumeToken,
		Archived:        recorded.Archived,
		PausedReason:    recorded.PausedReason,
		SoulFingerprint: recorded.SoulFingerprint,
	}
}

func optionsOf(recorded state.Session) lifecycle.Options {
	return lifecycle.Options{
		Parent:           recorded.Parent,
		MemoryProject:    recorded.MemoryProject,
		MemoryAgent:      recorded.MemoryAgent,
		ProjectPinned:    recorded.ProjectPinned,
		Extractor:        recorded.Extractor,
		Journal:          recorded.Journal,
		ConsolidateEvery: recorded.ConsolidateEvery,
		Gateways:         recorded.Gateways,
		Caps:             lifecycle.Caps{Cost: recorded.CostCap, Tokens: recorded.TokenCap, CohortCost: recorded.CohortCostCap, CohortTokens: recorded.CohortTokenCap},
	}
}

func recordOf(session lifecycle.Session) state.Session {
	runtime, options := session.Runtime, session.Options
	return state.Session{
		Name:             session.Name,
		ChannelID:        session.Channel,
		Type:             session.ChannelType,
		Owned:            session.OwnsChannel,
		GatewayOpenedAt:  session.OpenedAt,
		Cmd:              runtime.Cmd,
		Backend:          runtime.Backend,
		Vendor:           runtime.Vendor,
		ModelID:          runtime.Model,
		Agent:            runtime.Agent,
		SoulFingerprint:  session.SoulFingerprint,
		Host:             session.Host,
		Project:          session.Project,
		Repo:             session.Repository,
		Worktree:         session.Folder,
		Dir:              session.Directory,
		Base:             session.Base,
		Scratch:          session.Scratch,
		Account:          session.Account,
		Connection:       session.Connection,
		Language:         session.Language,
		Approvals:        session.Approvals,
		Person:           session.Owner.Person,
		Guest:            session.Owner.Guest,
		Parent:           options.Parent,
		MemoryProject:    options.MemoryProject,
		MemoryAgent:      options.MemoryAgent,
		ProjectPinned:    options.ProjectPinned,
		Extractor:        options.Extractor,
		Journal:          options.Journal,
		ConsolidateEvery: options.ConsolidateEvery,
		Gateways:         options.Gateways,
		CostCap:          options.Caps.Cost,
		TokenCap:         options.Caps.Tokens,
		CohortCostCap:    options.Caps.CohortCost,
		CohortTokenCap:   options.Caps.CohortTokens,
	}
}
