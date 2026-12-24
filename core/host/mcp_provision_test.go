package host

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
)

func TestWeightSplitsTheRegistryAsTheAgentSelectsIt(t *testing.T) {
	declared := []mcp.Server{{Name: "alpha", Command: "alpha-bin", Disabled: true}, {Name: "beta", Command: "beta-bin"}, {Name: "gamma", Command: "gamma-bin"}}
	selection, err := agent.Agent{}.SelectMCPFrom("", provisionedServers(declared))
	if err != nil {
		t.Fatal(err)
	}
	chosen := chosenBy(selection)
	selected := serversWhere(declared, chosen)
	withheld := serversWhere(declared, func(server mcp.Server) bool { return !chosen(server) })
	if len(selected) != 2 || selected[0].Name != "beta" || selected[1].Name != "gamma" {
		t.Fatalf("selected = %v, want the enabled beta and gamma in name order", selected)
	}
	if len(withheld) != 1 || withheld[0].Name != "alpha" {
		t.Fatalf("withheld = %v, want the disabled alpha", withheld)
	}
}

func TestProvisionFailureSpeaksTheAgentsWords(t *testing.T) {
	cause := errors.Join(errors.New("first"), &mcp.MissingEnvError{Server: "docs", Key: "TOKEN"})
	err := provisionFailure(cause)
	missing, ok := errors.AsType[*agent.MissingMCPEnvError](err)
	if !ok || missing.Server != "docs" || missing.Key != "TOKEN" {
		t.Fatalf("provision failure = %#v, want the missing TOKEN of docs", err)
	}
	if err.Error() != cause.Error() || !errors.Is(err, cause) {
		t.Fatalf("provision failure = %q, want the cause %q kept", err, cause)
	}
}
