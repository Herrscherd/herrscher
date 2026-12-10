package agent

import (
	"context"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
)

func switchSelfToolsOff(t *testing.T) {
	t.Helper()
	SetSelfToolsOff(true)
	t.Cleanup(func() { SetSelfToolsOff(false) })
}

func servedNames(document backendfixture.Workspace) []string {
	names := make([]string, 0, len(document.Servers))
	for _, server := range document.Servers {
		names = append(names, server.Name)
	}
	return names
}

func TestSelfToolsAreOnByDefault(t *testing.T) {
	if !selfToolsEnabled() {
		t.Fatal("self tools must be on by default")
	}
}

func TestProvisionMCPLeavesTheSelfToolsServerOutWhenTheSwitchIsOff(t *testing.T) {
	ensureFixtureDeclared()
	switchSelfToolsOff(t)
	wt := t.TempDir()
	if err := ProvisionMCP(context.Background(), wt, backendfixture.Kind, MCPSelection{}); err != nil {
		t.Fatal(err)
	}
	if names := servedNames(readFixtureWorkspace(t, wt)); slices.Contains(names, SelfToolsServer) {
		t.Fatalf("ProvisionMCP served %s although the self tools are off: %v", SelfToolsServer, names)
	}
}

func TestProvisionMCPCarriesTheSelfToolsServerWhenTheSwitchIsOn(t *testing.T) {
	ensureFixtureDeclared()
	wt := t.TempDir()
	if err := ProvisionMCP(context.Background(), wt, backendfixture.Kind, MCPSelection{}); err != nil {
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
