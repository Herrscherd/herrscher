package host

import (
	"context"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/cli"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestMemorySearchVerbReturnsFormattedHits(t *testing.T) {
	useFakeMemory(t, &fakeMemory{nodes: map[string]contracts.Node{
		"facts/a": {Key: "facts/a", Kind: contracts.KindDecision, Title: "Some Decision"},
	}})
	reg, err := NewRegistry(context.Background(), clitext.NewMessages(), NewMessages(), nil, Options{Runtime: testRuntime(t), Instance: IDSetting{Value: "inst"}, StatePath: t.TempDir() + "/s.json"})
	if err != nil {
		t.Fatal(err)
	}
	out, err := cli.Plain(reg.Dispatch(WithLocalOperator(context.Background()), []string{"memory", "search", "--text", "decision"}))
	if err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	if !strings.Contains(out, "facts/a") || !strings.Contains(out, "decision") || !strings.Contains(out, "Some Decision") {
		t.Errorf("output = %q, want key/kind/title present", out)
	}
}

func TestMemorySearchVerbRawFlag(t *testing.T) {
	mem := useFakeMemory(t, &fakeMemory{nodes: make(map[string]contracts.Node)})
	reg, err := NewRegistry(context.Background(), clitext.NewMessages(), NewMessages(), nil, Options{Runtime: testRuntime(t), Instance: IDSetting{Value: "inst"}, StatePath: t.TempDir() + "/s.json"})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := reg.Dispatch(WithLocalOperator(context.Background()), []string{"memory", "search", "--text", "x", "--raw"}); err != nil {
		t.Fatalf("dispatch with --raw: %v", err)
	}
	if !mem.lastQuery.IncludeRaw {
		t.Errorf("IncludeRaw = false, want true when --raw is set")
	}

	if _, err := reg.Dispatch(WithLocalOperator(context.Background()), []string{"memory", "search", "--text", "x"}); err != nil {
		t.Fatalf("dispatch without --raw: %v", err)
	}
	if mem.lastQuery.IncludeRaw {
		t.Errorf("IncludeRaw = true, want false when --raw is absent")
	}
}

func TestMemoryUnlinkVerbDispatchesToMemory(t *testing.T) {
	mem := useFakeMemory(t, &fakeMemory{nodes: make(map[string]contracts.Node)})
	reg, err := NewRegistry(WithLocalOperator(context.Background()), clitext.NewMessages(), NewMessages(), nil, Options{Runtime: testRuntime(t), Instance: IDSetting{Value: "inst"}, StatePath: t.TempDir() + "/s.json"})
	if err != nil {
		t.Fatal(err)
	}
	out, err := cli.Plain(reg.Dispatch(WithLocalOperator(context.Background()), []string{"memory", "unlink", "--from", "facts/a", "--to", "facts/b"}))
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
