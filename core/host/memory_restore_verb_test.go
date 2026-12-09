package host

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/Herrscherd/herrscher/core/cli"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
)

type restoreVerbMem struct {
	nodes      map[string]contracts.Node
	lastQuery  contracts.Query
	lastUnlink [2]string
}

func (m *restoreVerbMem) Recall(_ context.Context, key string, _ int) (contracts.Subgraph, error) {
	n, ok := m.nodes[key]
	if !ok {
		return contracts.Subgraph{}, fmt.Errorf("restoreVerbMem: no node at key %q", key)
	}
	return contracts.Subgraph{Root: n}, nil
}

func (m *restoreVerbMem) Record(_ context.Context, n contracts.Node) error {
	m.nodes[n.Key] = n
	return nil
}

func (m *restoreVerbMem) Search(_ context.Context, q contracts.Query) ([]contracts.Node, error) {
	m.lastQuery = q
	var hits []contracts.Node
	for _, n := range m.nodes {
		hits = append(hits, n)
	}
	return hits, nil
}
func (m *restoreVerbMem) Links(context.Context, string, string, string) error { return nil }
func (m *restoreVerbMem) Unlink(_ context.Context, from, to string) error {
	m.lastUnlink = [2]string{from, to}
	return nil
}
func (m *restoreVerbMem) Close() error { return nil }

type restoreCall struct {
	key   string
	force bool
}

type fakeCuration struct {
	restored []restoreCall
}

func (c *fakeCuration) Restore(_ context.Context, _ contracts.Memory, key string, force bool) (string, error) {
	c.restored = append(c.restored, restoreCall{key: key, force: force})
	return key, nil
}

func (c *fakeCuration) ApproveSkill(context.Context, contracts.Memory, string, bool) error {
	return nil
}

func (c *fakeCuration) Approved(contracts.Node) bool { return false }

func useCuration(t *testing.T, curation contracts.Curation) {
	t.Helper()
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	contracts.Default.Register(contracts.Plugin{
		Manifest: contracts.Manifest{Kind: "fake-curation", Category: contracts.CategoryOrchestrator},
		Curation: curation,
	})
}

func useRestoreMem(t *testing.T, m *restoreVerbMem, curation contracts.Curation) *restoreVerbMem {
	t.Helper()
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	contracts.Default.Register(contracts.Plugin{
		Manifest: contracts.Manifest{
			Kind:     "fake-restore-verb",
			Category: contracts.CategoryMemory,
		},
		Memory: func(context.Context, contracts.PluginConfig) (contracts.Memory, error) {
			return m, nil
		},
	})
	if curation != nil {
		contracts.Default.Register(contracts.Plugin{
			Manifest: contracts.Manifest{
				Kind:     "fake-curation",
				Category: contracts.CategoryOrchestrator,
			},
			Curation: curation,
		})
	}
	return m
}

func restoreRegistry(t *testing.T) *cli.Registry {
	t.Helper()
	reg, err := NewRegistry(context.Background(), clitext.NewMessages(), NewMessages(), nil, Options{Runtime: testRuntime(t), Instance: IDSetting{Value: "inst"}, StatePath: t.TempDir() + "/s.json"})
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestMemoryRestoreVerbHandsTheKeyToTheCurationPlugin(t *testing.T) {
	curation := &fakeCuration{}
	useRestoreMem(t, &restoreVerbMem{nodes: make(map[string]contracts.Node)}, curation)
	out, err := cli.Plain(restoreRegistry(t).Dispatch(context.Background(), []string{"memory", "restore", "--key", "facts/a"}))
	if err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	if out != "restored facts/a" {
		t.Errorf("output = %q, want %q", out, "restored facts/a")
	}
	if len(curation.restored) != 1 || curation.restored[0] != (restoreCall{key: "facts/a"}) {
		t.Fatalf("restore calls = %+v, want one restore of facts/a without force", curation.restored)
	}
}

func TestMemoryRestoreVerbForwardsTheForceFlag(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "an explicit true", args: []string{"--force", "true"}},
		{name: "a bare flag", args: []string{"--force"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			curation := &fakeCuration{}
			useRestoreMem(t, &restoreVerbMem{nodes: make(map[string]contracts.Node)}, curation)
			args := append([]string{"memory", "restore", "--key", "facts/a"}, tc.args...)
			if _, err := cli.Plain(restoreRegistry(t).Dispatch(context.Background(), args)); err != nil {
				t.Fatalf("dispatch: %v", err)
			}
			if len(curation.restored) != 1 || !curation.restored[0].force {
				t.Fatalf("restore calls = %+v, want one forced restore", curation.restored)
			}
		})
	}
}

func TestMemoryRestoreVerbRefusesWhenNoPluginOffersCuration(t *testing.T) {
	useRestoreMem(t, &restoreVerbMem{nodes: make(map[string]contracts.Node)}, nil)
	_, err := cli.Plain(restoreRegistry(t).Dispatch(context.Background(), []string{"memory", "restore", "--key", "facts/a"}))
	if !errors.Is(err, errNoCurationPlugin) {
		t.Fatalf("restore without a curation plugin: err = %v, want errNoCurationPlugin", err)
	}
}

func TestMemoryUnlinkVerbDispatchesToMemory(t *testing.T) {
	mem := useRestoreMem(t, &restoreVerbMem{nodes: make(map[string]contracts.Node)}, nil)
	reg, err := NewRegistry(context.Background(), clitext.NewMessages(), NewMessages(), nil, Options{Runtime: testRuntime(t), Instance: IDSetting{Value: "inst"}, StatePath: t.TempDir() + "/s.json"})
	if err != nil {
		t.Fatal(err)
	}
	out, err := cli.Plain(reg.Dispatch(context.Background(), []string{"memory", "unlink", "--from", "facts/a", "--to", "facts/b"}))
	if err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	if out != "unlinked facts/a -> facts/b" {
		t.Errorf("output = %q, want %q", out, "unlinked facts/a -> facts/b")
	}
	if mem.lastUnlink != [2]string{"facts/a", "facts/b"} {
		t.Errorf("Unlink not dispatched, got %+v", mem.lastUnlink)
	}
}

func TestMemoryRestoreVerbUnknownKeyErrors(t *testing.T) {
	useRestoreMem(t, &restoreVerbMem{nodes: make(map[string]contracts.Node)}, nil)
	reg, err := NewRegistry(context.Background(), clitext.NewMessages(), NewMessages(), nil, Options{Runtime: testRuntime(t), Instance: IDSetting{Value: "inst"}, StatePath: t.TempDir() + "/s.json"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reg.Dispatch(context.Background(), []string{"memory", "restore", "--key", "nope"}); err == nil {
		t.Fatal("expected an error restoring an unknown key")
	}
}
