package host

import (
	"context"
	"log/slog"
	"os"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/bridge"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func provisionSeedScope(ctx context.Context, mem contracts.Memory, project, agent string) {
	provisioner, ok := mem.(contracts.Provisioner)
	if !ok {
		return
	}
	if project != "" {
		obs.LogCleanup(provisioner.EnsureProject(ctx, contracts.ProjectKey(project), project))
	}
	if agent != "" {
		obs.LogCleanup(provisioner.EnsureAgent(ctx, contracts.AgentKey(agent), agent))
	}
}

func seedOrchestrator(ctx context.Context, messages *clitext.Messages, sess state.Session, explicitProject bool, learnedSkills string) (contracts.Orchestrator, contracts.Memory, error) {
	memProject, memAgent := sess.MemoryRoots()
	resolver, err := newResolverWithTLS(messages, nil, os.Getenv("HERRSCHER_NATS"), RemoteTLSFromEnv())
	if err != nil {
		return nil, nil, err
	}
	mem, _, err := resolver.Memory(ctx, contracts.Default.Memories(), os.Getenv)
	if err != nil {
		return nil, nil, err
	}
	provisionSeedScope(ctx, mem, memProject, memAgent)
	orch, orchResolved, err := resolver.Orchestrator(ctx, contracts.Default.Orchestrators())
	if err != nil {
		closeMemory(mem)
		return nil, nil, err
	}
	if orchResolved {
		return orch, mem, nil
	}
	orch, found, err := buildLocalOrchestrator(ctx, resolver.log, sess, mem, memProject, memAgent, explicitProject, learnedSkills)
	if err != nil {
		closeMemory(mem)
		return nil, nil, err
	}
	if !found {
		return nil, mem, nil
	}
	return orch, mem, nil
}

func buildLocalOrchestrator(ctx context.Context, log *slog.Logger, sess state.Session, mem contracts.Memory, memProject, memAgent string, explicitProject bool, learnedSkills string) (contracts.Orchestrator, bool, error) {
	orchestrators := contracts.Default.Orchestrators()
	for idx := range orchestrators {
		plugin := orchestrators[idx]
		if plugin.Orchestrator == nil {
			continue
		}
		cfg, err := contracts.Resolve(plugin.Manifest.Config, os.Getenv)
		if err != nil {
			return nil, false, err
		}
		ApplyOrchestratorScope(&cfg, sess.Name, memProject, memAgent, sess.Extractor, sess.Journal, sess.ConsolidateEvery, explicitProject)
		ApplyLearnedSkillsDefault(&cfg, learnedSkills)
		orch, err := NewLocalOrchestrator(ctx, log, plugin, cfg, mem)
		if err != nil {
			return nil, false, err
		}
		return orch, true, nil
	}
	return nil, false, nil
}

// NewLocalOrchestrator starts a local orchestrator plugin on the memory it recalls from, with the skills the projection rejects left out.
func NewLocalOrchestrator(ctx context.Context, log *slog.Logger, plugin contracts.Plugin, cfg contracts.PluginConfig, mem contracts.Memory) (contracts.Orchestrator, error) {
	return plugin.Orchestrator(ctx, cfg, bridge.ProjectableMemory(log, mem))
}

func closeMemory(mem contracts.Memory) {
	if mem != nil {
		obs.LogCleanup(mem.Close())
	}
}
