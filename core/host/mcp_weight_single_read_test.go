package host

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/agent"
)

func TestWeightSelectsFromTheRegistryItReports(t *testing.T) {
	found := agent.Agent{MCPSource: func() ([]agent.MCPServer, error) {
		t.Fatal("the weight selection read the MCP registry a second time")
		return nil, nil
	}}
	declared := []agent.MCPServer{{Name: "beta", Command: "beta-bin"}, {Name: "alpha", Command: "alpha-bin", Disabled: true}, {Name: "gamma", Command: "gamma-bin"}}
	servers, selection, err := weightServers(found, declared, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(servers) != 2 || servers[0].Name != "beta" || servers[1].Name != "gamma" {
		t.Fatalf("servers = %v, want the enabled beta and gamma in name order", servers)
	}
	if len(selection.Dropped) != 0 || len(selection.Kept) != 2 {
		t.Fatalf("selection = %+v, want beta and gamma kept", selection)
	}
}
