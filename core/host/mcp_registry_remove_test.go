package host

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/mcpregistry"
	"github.com/Herrscherd/herrscher/core/vault"
)

func TestMCPRemoveRefusesANameThatReachesAnotherServersSecret(t *testing.T) {
	cmds, store := mcpTestRegistry(t, fakeProbe("", false))
	if _, err := runMCP(t, cmds, verbMCPAdd, map[string]string{paramName: "a", paramMCPCmd: "a-mcp", paramMCPEnv: `{"b.TOKEN":"` + knownMCPSecret + `"}`}); err != nil {
		t.Fatal(err)
	}
	_, err := runMCP(t, cmds, verbMCPRemove, map[string]string{paramName: "a.b"})
	if _, ok := errors.AsType[*agent.InvalidMCPNameError](err); !ok || !strings.Contains(err.Error(), "server name a.b is not valid") {
		t.Fatalf("remove of a.b = %v, want the invalid name refusal", err)
	}
	record, ok := store.FindMCPServer("a")
	if !ok {
		t.Fatal("the refused remove dropped server a from the registry")
	}
	server, err := mcpregistry.Resolve(context.Background(), record, mcpregistry.NewKeeper(vault.DefaultDir()))
	if err != nil || server.Env["b.TOKEN"] != knownMCPSecret {
		t.Fatalf("the secret of server a after the refused remove = %v, %v, want it kept", server.Env, err)
	}
}
