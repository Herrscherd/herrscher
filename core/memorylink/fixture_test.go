package memorylink

import (
	"cmp"
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

const remoteSkillKey = "skill/from-the-remote-vault"

func testResolver(t *testing.T, remote bool, servers string) *Resolver {
	t.Helper()
	resolver, err := NewResolver(Settings{Messages: clitext.NewMessages(), Log: slog.New(slog.DiscardHandler), Remote: remote, Servers: servers})
	if err != nil {
		t.Fatal(err)
	}
	return resolver
}

func told(lang i18n.Language, err error) string {
	text, _ := clitext.NewMessages().ErrorText(lang, err)
	return text
}

func remoteVault() *fakeMemory {
	return &fakeMemory{nodes: map[string]contracts.Node{
		remoteSkillKey: {Key: remoteSkillKey, Kind: contracts.KindSkill, Title: "from-the-remote-vault", Body: "Run make ship.", Meta: map[string]string{contracts.MetaState: contracts.StateActive}},
	}}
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

func firstKey(ctx context.Context, t *testing.T, mem contracts.Memory) string {
	t.Helper()
	if mem == nil {
		return ""
	}
	hits, err := mem.Search(ctx, contracts.Query{Kinds: []contracts.NodeKind{contracts.KindSkill}})
	if err != nil {
		t.Errorf("search: %v", err)
	}
	return joinedKeys(hits)
}

func joinedKeys(nodes []contracts.Node) string {
	keys := make([]string, len(nodes))
	for index := range nodes {
		keys[index] = nodes[index].Key
	}
	return strings.Join(keys, " ")
}

type fakeMemory struct {
	nodes map[string]contracts.Node
}

func (m *fakeMemory) Recall(_ context.Context, key string, _ int) (contracts.Subgraph, error) {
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

func (m *fakeMemory) Search(context.Context, contracts.Query) ([]contracts.Node, error) {
	hits := make([]contracts.Node, 0, len(m.nodes))
	for _, n := range m.nodes {
		hits = append(hits, n)
	}
	slices.SortFunc(hits, func(left, right contracts.Node) int {
		return cmp.Compare(left.Key, right.Key)
	})
	return hits, nil
}
func (m *fakeMemory) Links(context.Context, string, string, string) error { return nil }
func (m *fakeMemory) Unlink(context.Context, string, string) error        { return nil }
func (m *fakeMemory) Close() error                                        { return nil }

type closeGuardMemory struct {
	contracts.Memory

	closeCalls atomic.Int32
}

func newCloseGuardMemory() *closeGuardMemory { return &closeGuardMemory{} }

func (m *closeGuardMemory) Close() error {
	m.closeCalls.Add(1)
	return nil
}
