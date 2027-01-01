package host

import (
	"cmp"
	"context"
	"fmt"
	"io/fs"
	"slices"
	"sync/atomic"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/memory"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

type fakeMemory struct {
	nodes      map[string]memory.Node
	lastQuery  memory.Query
	lastUnlink [2]string
	recallErr  error
}

func (m *fakeMemory) Recall(_ context.Context, key string, _ int) (memory.Subgraph, error) {
	if m.recallErr != nil {
		return memory.Subgraph{}, m.recallErr
	}
	n, ok := m.nodes[key]
	if !ok {
		return memory.Subgraph{}, fmt.Errorf("fakeMemory: no node at key %q: %w", key, fs.ErrNotExist)
	}
	return memory.Subgraph{Root: n}, nil
}

func (m *fakeMemory) Record(_ context.Context, n memory.Node) error {
	m.nodes[n.Key] = n
	return nil
}

func (m *fakeMemory) Search(_ context.Context, q memory.Query) ([]memory.Node, error) {
	m.lastQuery = q
	hits := make([]memory.Node, 0, len(m.nodes))
	for _, n := range m.nodes {
		hits = append(hits, n)
	}
	slices.SortFunc(hits, func(left, right memory.Node) int {
		return cmp.Compare(left.Key, right.Key)
	})
	if q.Limit > 0 && len(hits) > q.Limit {
		hits = hits[:q.Limit]
	}
	return hits, nil
}
func (m *fakeMemory) Links(context.Context, string, string, string) error { return nil }
func (m *fakeMemory) Unlink(_ context.Context, from, to string) error {
	m.lastUnlink = [2]string{from, to}
	return nil
}
func (m *fakeMemory) Close() error { return nil }

func useFakeMemory(t *testing.T, m *fakeMemory) *fakeMemory {
	t.Helper()
	saved := plugin.Default
	t.Cleanup(func() { plugin.Default = saved })
	plugin.Default = plugin.Registry{}
	plugin.Default.Register(plugin.Plugin{
		Manifest: contracts.Manifest{
			Kind:     "fake-memory",
			Category: contracts.CategoryMemory,
		},
		Memory: func(context.Context, contracts.PluginConfig) (memory.Memory, error) {
			return m, nil
		},
	})
	return m
}

func registerLocalMemoryTrap(t *testing.T) *atomic.Int32 {
	t.Helper()
	saved := plugin.Default
	t.Cleanup(func() { plugin.Default = saved })
	plugin.Default = plugin.Registry{}
	var opened atomic.Int32
	plugin.Default.Register(plugin.Plugin{
		Manifest: contracts.Manifest{Kind: "local-memory", Category: contracts.CategoryMemory},
		Memory: func(context.Context, contracts.PluginConfig) (memory.Memory, error) {
			opened.Add(1)
			return &fakeMemory{nodes: make(map[string]memory.Node)}, nil
		},
	})
	return &opened
}
