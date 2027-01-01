package agentlaunch

import (
	"context"
	"log/slog"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/memory"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/scope"
)

type seedRecallingOrchestrator struct {
	memory.Orchestrator

	memory memory.Memory
}

type seedSharedTwinMemory struct {
	memory.Memory
}

func (seedSharedTwinMemory) Recall(context.Context, string, int) (memory.Subgraph, error) {
	return memory.Subgraph{Nodes: []memory.Node{
		{Key: "agents/alpha/skills/deploy", Kind: memory.KindSkill, Title: "Private", Body: " \n"},
		{Key: "projects/p/skills/deploy", Kind: memory.KindSkill, Title: "Shared", Body: "Run make ship."},
	}}, nil
}

func TestSeedOrchestratorRecallLeavesOutAnEmptyPrivateSkill(t *testing.T) {
	saved := plugin.Default
	t.Cleanup(func() { plugin.Default = saved })
	plugin.Default = plugin.Registry{}
	plugin.Register(plugin.Plugin{
		Manifest: contracts.Manifest{Kind: "fake", Category: contracts.CategoryOrchestrator},
		Orchestrator: func(_ context.Context, _ contracts.PluginConfig, mem memory.Memory) (memory.Orchestrator, error) {
			return seedRecallingOrchestrator{memory: mem}, nil
		},
	})
	orch, found, err := buildLocalOrchestrator(context.Background(), slog.New(slog.DiscardHandler), seedSharedTwinMemory{}, scope.Work{Project: "p", Agent: "alpha"}, scope.LearnedSkills{})
	if err != nil {
		t.Fatalf("buildLocalOrchestrator: %v", err)
	}
	if !found {
		t.Fatal("no local orchestrator was built")
	}
	built, ok := orch.(seedRecallingOrchestrator)
	if !ok {
		t.Fatalf("orchestrator = %T, want the registered plugin's", orch)
	}
	sg, err := built.memory.Recall(context.Background(), "agents/alpha", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(sg.Nodes) != 1 || sg.Nodes[0].Key != "projects/p/skills/deploy" {
		t.Fatalf("seed recall = %+v, want the shared skill alone", sg.Nodes)
	}
}

func TestBuildLocalOrchestratorHandsThePluginTheDaemonLearnedSkills(t *testing.T) {
	saved := plugin.Default
	t.Cleanup(func() { plugin.Default = saved })
	plugin.Default = plugin.Registry{}
	var received contracts.PluginConfig
	plugin.Register(plugin.Plugin{
		Manifest: contracts.Manifest{
			Kind:     "fake",
			Category: contracts.CategoryOrchestrator,
			Config:   []contracts.Setting{{Key: "learned-skills", Env: "MEMORY_LEARNED_SKILLS"}},
		},
		Orchestrator: func(_ context.Context, cfg contracts.PluginConfig, _ memory.Memory) (memory.Orchestrator, error) {
			received = cfg
			return seedRecallingOrchestrator{}, nil
		},
	})
	for _, tc := range []struct {
		name   string
		env    string
		daemon scope.LearnedSkills
		want   string
	}{
		{name: "daemon on", daemon: scope.LearnedSkills{Chosen: true, Enabled: true}, want: "true"},
		{name: "daemon off", daemon: scope.LearnedSkills{Chosen: true}, want: "false"},
		{name: "no daemon default", want: ""},
		{name: "environment beats the daemon", env: "false", daemon: scope.LearnedSkills{Chosen: true, Enabled: true}, want: "false"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("MEMORY_LEARNED_SKILLS", tc.env)
			if _, _, err := buildLocalOrchestrator(context.Background(), slog.New(slog.DiscardHandler), seedSharedTwinMemory{}, scope.Work{Project: "p", Agent: "alpha"}, tc.daemon); err != nil {
				t.Fatal(err)
			}
			if got := received.Get("learned-skills"); got != tc.want {
				t.Fatalf("learned-skills = %q, want %q", got, tc.want)
			}
		})
	}
}
