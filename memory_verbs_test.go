package main

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/instance"
)

var errNoNode = errors.New("no node at this key")

type verbMemory struct {
	contracts.Memory

	nodes map[string]contracts.Node
}

func (m *verbMemory) Record(_ context.Context, node contracts.Node) error {
	m.nodes[node.Key] = node
	return nil
}

func (m *verbMemory) Locate(_ context.Context, key string) (contracts.Location, error) {
	if _, ok := m.nodes[key]; !ok {
		return contracts.Location{}, errNoNode
	}
	return contracts.Location{File: "file:///notes/" + key + ".md", Link: "notes://open/" + key}, nil
}

func (m *verbMemory) Delete(_ context.Context, key string) error {
	if _, ok := m.nodes[key]; !ok {
		return errNoNode
	}
	delete(m.nodes, key)
	return nil
}

func (m *verbMemory) Close() error { return nil }

func useVerbMemory(t *testing.T) {
	t.Helper()
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	mem := &verbMemory{nodes: make(map[string]contracts.Node)}
	contracts.Register(contracts.Plugin{
		Manifest: contracts.Manifest{Kind: "notes", Category: contracts.CategoryMemory},
		Memory:   func(context.Context, contracts.PluginConfig) (contracts.Memory, error) { return mem, nil },
	})
}

func mkReg(t *testing.T) *cli.Registry {
	t.Helper()
	reg, err := host.NewRegistry(context.Background(), clitext.NewMessages(), nil, host.Options{Runtime: testRuntime(t), Instance: instance.Request{Instance: instance.Setting{Value: "inst"}}, StatePath: t.TempDir() + "/s.json"})
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestMemoryLocateVerb(t *testing.T) {
	useVerbMemory(t)
	reg := mkReg(t)
	ctx := host.WithLocalOperator(context.Background())
	if _, err := reg.Dispatch(ctx, []string{"memory", "record", "--key", "a/b", "--kind", "decision", "--title", "T"}); err != nil {
		t.Fatal(err)
	}
	located, locateErr := reg.Dispatch(ctx, []string{"memory", "locate", "--key", "a/b", "--json"})
	out, err := cli.Render(clitext.NewMessages(), located, locateErr, true, i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	var loc contracts.Location
	if err := json.Unmarshal([]byte(out), &loc); err != nil {
		t.Fatalf("bad json %q: %v", out, err)
	}
	if want := (contracts.Location{File: "file:///notes/a/b.md", Link: "notes://open/a/b"}); loc != want {
		t.Fatalf("location = %+v, want %+v", loc, want)
	}
}

func TestMemoryRecordRejectsUnknownKind(t *testing.T) {
	useVerbMemory(t)
	reg := mkReg(t)
	if _, err := reg.Dispatch(context.Background(), []string{"memory", "record", "--key", "z", "--kind", "bogus"}); err == nil {
		t.Fatal("expected error for unknown kind")
	}
}

func TestMemoryForgetVerb(t *testing.T) {
	useVerbMemory(t)
	reg := mkReg(t)
	ctx := host.WithLocalOperator(context.Background())
	if _, err := reg.Dispatch(ctx, []string{"memory", "record", "--key", "x", "--kind", "decision"}); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.Dispatch(ctx, []string{"memory", "forget", "--key", "x"}); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.Dispatch(ctx, []string{"memory", "locate", "--key", "x"}); err == nil {
		t.Fatal("expected locate to fail after forget")
	}
}
