package main

import (
	"context"
	"log/slog"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/memory"
)

type recordingMem struct {
	projects  [][2]string
	agents    [][2]string
	known     []memory.Node
	searchErr error
}

func (m *recordingMem) Recall(context.Context, string, int) (memory.Subgraph, error) {
	return memory.Subgraph{}, nil
}
func (m *recordingMem) Record(context.Context, memory.Node) error { return nil }
func (m *recordingMem) Search(context.Context, memory.Query) ([]memory.Node, error) {
	return m.known, m.searchErr
}
func (m *recordingMem) Links(context.Context, string, string, string) error { return nil }
func (m *recordingMem) Unlink(context.Context, string, string) error        { return nil }
func (m *recordingMem) Close() error                                        { return nil }
func (m *recordingMem) EnsureProject(_ context.Context, key, title string) error {
	m.projects = append(m.projects, [2]string{key, title})
	return nil
}

func (m *recordingMem) EnsureAgent(_ context.Context, key, title string) error {
	m.agents = append(m.agents, [2]string{key, title})
	return nil
}

func TestProvisionScopeEnsuresBothRoots(t *testing.T) {
	m := &recordingMem{}
	provisionScope(context.Background(), m, "game", "scripter", slog.Default())

	if len(m.projects) != 1 || m.projects[0] != [2]string{"projects/game", "game"} {
		t.Fatalf("project root not ensured: %+v", m.projects)
	}
	if len(m.agents) != 1 || m.agents[0] != [2]string{"agents/scripter", "scripter"} {
		t.Fatalf("agent root not ensured: %+v", m.agents)
	}
}

func TestProvisionScopeSkipsEmptyNames(t *testing.T) {
	m := &recordingMem{}
	provisionScope(context.Background(), m, "", "", slog.Default())
	if len(m.projects) != 0 || len(m.agents) != 0 {
		t.Fatalf("empty names must ensure nothing: %+v %+v", m.projects, m.agents)
	}
}

func TestProvisionScopeIgnoresNonProvisioner(*testing.T) {
	var mem memory.Memory = &struct{ memory.Memory }{}
	provisionScope(context.Background(), mem, "game", "scripter", slog.Default())
}
