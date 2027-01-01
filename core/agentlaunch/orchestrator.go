package agentlaunch

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/memory"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/memorylink"
	"github.com/Herrscherd/herrscher/core/scope"
	"github.com/Herrscherd/herrscher/core/skills"
)

func provisionSeedScope(ctx context.Context, mem memory.Memory, project, agent string) {
	provisioner, ok := mem.(memory.Provisioner)
	if !ok {
		return
	}
	if project != "" {
		obs.LogCleanup(provisioner.EnsureProject(ctx, memory.ProjectKey(project), project))
	}
	if agent != "" {
		obs.LogCleanup(provisioner.EnsureAgent(ctx, memory.AgentKey(agent), agent))
	}
}

// Orchestrator starts the orchestrator of a session on the memory it borrows. What it returns to close gives the memory back; it returns a nil orchestrator when no orchestrator plugin is installed.
func Orchestrator(ctx context.Context, memories memorylink.Source, sess state.Session, explicitProject bool, learnedSkills scope.LearnedSkills) (memory.Orchestrator, io.Closer, error) {
	memProject, memAgent := sess.MemoryRoots()
	work := scope.Work{
		Session: sess.Name, Project: memProject, ProjectExplicit: explicitProject, Agent: memAgent,
		Extractor: sess.Extractor, Journal: sess.Journal, ConsolidateEvery: sess.ConsolidateEvery,
	}
	mem, release, err := memories.Borrow(ctx)
	if err != nil && !errors.Is(err, memorylink.ErrNoPlugin) {
		return nil, nil, err
	}
	provisionSeedScope(ctx, mem, memProject, memAgent)
	orch, found, err := buildLocalOrchestrator(ctx, obs.NewLogger(os.Stderr, slog.LevelInfo), mem, work, learnedSkills)
	if err != nil {
		if release != nil {
			obs.CloseRead(release)
		}
		return nil, nil, err
	}
	if !found {
		return nil, release, nil
	}
	return orch, release, nil
}

func buildLocalOrchestrator(ctx context.Context, log *slog.Logger, mem memory.Memory, work scope.Work, learnedSkills scope.LearnedSkills) (memory.Orchestrator, bool, error) {
	orchestrators := plugin.Default.Orchestrators()
	for idx := range orchestrators {
		declared := orchestrators[idx]
		if declared.Orchestrator == nil {
			continue
		}
		cfg, err := plugin.Resolve(declared.Manifest.Config, os.Getenv)
		if err != nil {
			return nil, false, err
		}
		work.Configure(&cfg)
		learnedSkills.Configure(&cfg)
		orch, err := NewLocalOrchestrator(ctx, log, declared, cfg, mem)
		if err != nil {
			return nil, false, err
		}
		return orch, true, nil
	}
	return nil, false, nil
}

// NewLocalOrchestrator starts a local orchestrator plugin on the memory it recalls from, with the skills the projection rejects left out.
func NewLocalOrchestrator(ctx context.Context, log *slog.Logger, declared plugin.Plugin, cfg contracts.PluginConfig, mem memory.Memory) (memory.Orchestrator, error) {
	return declared.Orchestrator(ctx, cfg, skills.ProjectableMemory(log, mem))
}
