package agent

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/backendfixture"
)

func servedNames(document backendfixture.Workspace) []string {
	names := make([]string, 0, len(document.Servers))
	for idx := range document.Servers {
		names = append(names, document.Servers[idx].Name)
	}
	return names
}

func TestProvisionMCPLeavesTheSelfToolsServerOutWhenTheSwitchIsOff(t *testing.T) {
	ensureFixtureDeclared()
	wt := t.TempDir()
	if err := (Workspaces{SelfToolsOff: true}).ProvisionMCP(context.Background(), SessionWorkspace{Worktree: wt, Kind: backendfixture.Kind, Selection: MCPSelection{}}); err != nil {
		t.Fatal(err)
	}
	if names := servedNames(readFixtureWorkspace(t, wt)); slices.Contains(names, SelfToolsServer) {
		t.Fatalf("ProvisionMCP served %s although the self tools are off: %v", SelfToolsServer, names)
	}
}

func TestProvisionMCPCarriesTheSelfToolsServerWhenTheSwitchIsOn(t *testing.T) {
	ensureFixtureDeclared()
	wt := t.TempDir()
	if err := (Workspaces{}).ProvisionMCP(context.Background(), SessionWorkspace{Worktree: wt, Kind: backendfixture.Kind, Selection: MCPSelection{}}); err != nil {
		t.Fatal(err)
	}
	if names := servedNames(readFixtureWorkspace(t, wt)); !slices.Contains(names, SelfToolsServer) {
		t.Fatalf("the workspace serves %v, want %s while the self tools are on", names, SelfToolsServer)
	}
}

func TestWorkspaceOmitsTheSelfToolsServerWhenTheOperatorSwitchesItOff(t *testing.T) {
	input := workspaceInput{bin: "/bin/herrscher", selfTools: false}
	for _, server := range input.contractServers() {
		if server.Name == SelfToolsServer {
			t.Fatalf("the workspace carries %s although the self tools are off", SelfToolsServer)
		}
	}
	input.selfTools = true
	found := false
	for _, server := range input.contractServers() {
		found = found || server.Name == SelfToolsServer
	}
	if !found {
		t.Fatalf("the workspace misses %s while the self tools are on", SelfToolsServer)
	}
}

func TestTheSelfToolsServerReachesItsDaemonAndWaitsForTheOperator(t *testing.T) {
	ensureFixtureDeclared()
	wt := t.TempDir()
	if err := (Workspaces{HookWait: time.Hour}).ProvisionMCP(context.Background(), SessionWorkspace{Worktree: wt, Kind: backendfixture.Kind, Selection: MCPSelection{}}); err != nil {
		t.Fatal(err)
	}
	document := readFixtureWorkspace(t, wt)
	idx := slices.IndexFunc(document.Servers, func(server backendfixture.WorkspaceServer) bool { return server.Name == SelfToolsServer })
	if idx < 0 {
		t.Fatalf("the workspace serves no %s", SelfToolsServer)
	}
	served := document.Servers[idx]
	for _, name := range []string{"HERRSCHER_COMMAND_SOCKET", "HERRSCHER_SESSION", "HERRSCHER_SESSION_TOKEN", "HOME", "PATH"} {
		if !slices.Contains(served.EnvForward, name) {
			t.Fatalf("%s forwards %v, missing %s", SelfToolsServer, served.EnvForward, name)
		}
	}
	if served.ToolTimeout != SelfToolsCallWait(time.Hour) {
		t.Fatalf("%s tool timeout = %v, want %v", SelfToolsServer, served.ToolTimeout, SelfToolsCallWait(time.Hour))
	}
}
