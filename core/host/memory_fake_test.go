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
)

type fakeMemory struct {
	nodes      map[string]contracts.Node
	lastQuery  contracts.Query
	lastUnlink [2]string
	recallErr  error
}

func (m *fakeMemory) Recall(_ context.Context, key string, _ int) (contracts.Subgraph, error) {
	if m.recallErr != nil {
		return contracts.Subgraph{}, m.recallErr
	}
	n, ok := m.nodes[key]
	if !ok {
		return contracts.Subgraph{}, fmt.Errorf("fakeMemory: no node at key %q: %w", key, fs.ErrNotExist)
	}
	return contracts.Subgraph{Root: n}, nil
}

func (m *fakeMemory) Record(_ context.Context, n contracts.Node) error {
	m.nodes[n.Key] = n
	return nil
}

func (m *fakeMemory) Search(_ context.Context, q contracts.Query) ([]contracts.Node, error) {
	m.lastQuery = q
	hits := make([]contracts.Node, 0, len(m.nodes))
	for _, n := range m.nodes {
		hits = append(hits, n)
	}
	slices.SortFunc(hits, func(left, right contracts.Node) int {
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
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	contracts.Default.Register(contracts.Plugin{
		Manifest: contracts.Manifest{
			Kind:     "fake-memory",
			Category: contracts.CategoryMemory,
		},
		Memory: func(context.Context, contracts.PluginConfig) (contracts.Memory, error) {
			return m, nil
		},
	})
	return m
}

func registerLocalMemoryTrap(t *testing.T) *atomic.Int32 {
	t.Helper()
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	var opened atomic.Int32
	contracts.Default.Register(contracts.Plugin{
		Manifest: contracts.Manifest{Kind: "local-memory", Category: contracts.CategoryMemory},
		Memory: func(context.Context, contracts.PluginConfig) (contracts.Memory, error) {
			opened.Add(1)
			return &fakeMemory{nodes: make(map[string]contracts.Node)}, nil
		},
	})
	return &opened
}
