package agent

import "testing"

func TestAProvisioningPassResolvesTheRegistryOnce(t *testing.T) {
	home := t.TempDir()
	writeHomeFiles(t, home)
	resolutions := 0
	registry := MCPSource(func() ([]MCPServer, error) {
		resolutions++
		return []MCPServer{{Name: "alpha", Command: "alpha-bin"}}, nil
	})
	provisioned := fixtureAgent(Agent{Name: "pass", Home: home, MCPSource: registry.Once()})
	if _, err := provisioned.SelectMCP(""); err != nil {
		t.Fatal(err)
	}
	if err := (Workspaces{}).Materialize(t.Context(), provisioned, t.TempDir(), ""); err != nil {
		t.Fatal(err)
	}
	if resolutions != 1 {
		t.Fatalf("a provisioning pass resolved the MCP registry %d times, want 1", resolutions)
	}
}
