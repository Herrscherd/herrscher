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
	reg, _, err := buildTestRegistry(ctx, Options{Runtime: testRuntime(t), StatePath: t.TempDir() + "/s.json", DefaultCmd: "banyan", Language: i18n.English, Warnings: io.Discard}, st, sup, nil, newApprovalTableWithNoMountedLeaf(io.Discard), newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, cmd := range reg.Commands() {
		checked += requireDeclaredHelp(t, cmd.Path, cmd.Help)
		for _, param := range cmd.Params {
			checked += requireDeclaredHelp(t, cmd.Path, param.Help)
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
