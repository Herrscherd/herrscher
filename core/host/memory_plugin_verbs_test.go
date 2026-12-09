package host

import (
	"context"
	"io"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

func TestAPluginAdminMemoryVerbIsRefusedToAnAgentSession(t *testing.T) {
	verb := contracts.MemoryVerb{
		Cmd: contracts.New("memory", "probe").Access(contracts.ResourceFolder, contracts.LevelAdmin).Do(nil),
		Run: func(context.Context, contracts.Memory, contracts.Input) (contracts.Result, error) {
			return contracts.Result{}, nil
		},
	}
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := addPluginMemoryVerbs(reg, newHostMessages(), []contracts.MemoryVerb{verb}); err != nil {
		t.Fatalf("addPluginMemoryVerbs: %v", err)
	}
	path, _, ok := reg.Resolve([]string{"memory", "probe"})
	if !ok {
		t.Fatal("the plugin memory verb does not resolve")
	}
	req := authz.Request{Principal: authz.SessionPrincipal("s1"), Path: path, Contributed: true, Access: reg.AccessOf(path)}
	if runs, why := authz.Decide(req, authz.RoleAgent); runs {
		t.Fatalf("a plugin admin verb ran for an agent session: %+v", why)
	}
}

func TestPluginMemoryVerbsRunAgainstTheFirstMemory(t *testing.T) {
	mem := useFakeMemory(t, &fakeMemory{nodes: make(map[string]contracts.Node)})
	var received contracts.Memory
	verb := contracts.MemoryVerb{
		Cmd: contracts.New("memory", "probe").Do(nil),
		Run: func(_ context.Context, m contracts.Memory, _ contracts.Input) (contracts.Result, error) {
			received = m
			return contracts.Result{}, nil
		},
	}
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := addPluginMemoryVerbs(reg, newHostMessages(), []contracts.MemoryVerb{verb}); err != nil {
		t.Fatalf("addPluginMemoryVerbs: %v", err)
	}
	if _, err := reg.Dispatch(context.Background(), []string{"memory", "probe"}); err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	if received != mem {
		t.Fatalf("verb ran against %v, want the first memory %v", received, mem)
	}
}

func TestBuildRegistryOffersAPluginMemoryVerb(t *testing.T) {
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	contracts.Default.Register(contracts.Plugin{
		Manifest: contracts.Manifest{Kind: "fake-verbs", Category: contracts.CategoryOrchestrator},
		MemoryVerbs: []contracts.MemoryVerb{{
			Cmd: contracts.New("memory", "restore").Do(nil),
			Run: func(context.Context, contracts.Memory, contracts.Input) (contracts.Result, error) {
				return contracts.Result{}, nil
			},
		}},
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	approvalTab := newApprovalTable(io.Discard)
	sessionTab := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	st := state.NewState(t.TempDir() + "/s.json")
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	reg, _, err := buildRegistry(ctx, Deps{}, Options{Runtime: testRuntime(t), StatePath: t.TempDir() + "/s.json", DefaultCmd: "claude", Language: i18n.English}, st, sup, "", nil, approvalTab, sessionTab)
	if err != nil {
		t.Fatal(err)
	}
	specs, err := reg.Specs(i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	for _, spec := range specs {
		if strings.Join(spec.Path, " ") == "memory restore" {
			return
		}
	}
	t.Fatal("memory restore, declared by a plugin, is not offered by the host registry")
}
