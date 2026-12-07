package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestWithMCPConfigPathHandsTheSessionFileToTheBackend(t *testing.T) {
	env := withMCPConfigPath(map[string]string{"A": "1"}, "/state/mcp-sessions/s1/mcp.json")
	if env[contracts.EnvMCPConfig] != "/state/mcp-sessions/s1/mcp.json" {
		t.Fatalf("env = %v, want the session file under %s", env, contracts.EnvMCPConfig)
	}
	if env["A"] != "1" {
		t.Fatalf("env = %v, want the other variables kept", env)
	}
}

func TestWithMCPConfigPathLeavesTheEnvironmentAloneWithoutAFile(t *testing.T) {
	base := map[string]string{"A": "1"}
	env := withMCPConfigPath(base, "")
	if _, set := env[contracts.EnvMCPConfig]; set {
		t.Fatalf("env = %v, want no MCP config variable without a file", env)
	}
}
