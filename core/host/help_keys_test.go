package host

import (
	"context"
	"io"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

func TestEveryHostCommandHelpIsADeclaredKey(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	st := state.NewState(t.TempDir() + "/s.json")
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	reg, _, err := buildTestRegistry(ctx, Options{Runtime: testRuntime(t), StatePath: t.TempDir() + "/s.json", DefaultCmd: "banyan", Language: i18n.English, Warnings: io.Discard}, st, sup, nil, newApprovalTableWithNoMountedLeaf(io.Discard), newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	leaves := reg.Index().Leaves()
	for index := range leaves {
		leaf := &leaves[index]
		checked += requireDeclaredHelp(t, leaf.Path, leaf.Help)
		for _, param := range leaf.Params {
			checked += requireDeclaredHelp(t, leaf.Path, param.Help)
		}
	}
	if checked == 0 {
		t.Fatal("the host command tree declares no help, the guard checked nothing")
	}
}

func requireDeclaredHelp(t *testing.T, path []string, help string) int {
	t.Helper()
	if help == "" {
		return 0
	}
	if _, err := clitext.DeclaredKey(help); err != nil {
		t.Errorf("command %v: help %q is not a declared key: %v", path, help, err)
	}
	return 1
}
