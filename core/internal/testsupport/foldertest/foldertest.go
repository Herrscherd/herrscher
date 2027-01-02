// Package foldertest declares agents and MCP servers for tests, and reads back what was written into the folder of a session.
package foldertest

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/provision"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

const profilesMode = 0o600

// Source gives the MCP servers store declares, as the daemon gives them.
func Source(tb testing.TB, store *state.State) provision.SourceOf {
	tb.Helper()
	catalog := mcpregistry.NewCatalog(store, mcpregistry.NewKeeper(tb.TempDir()))
	return func(ctx context.Context, scope provision.Scope) agent.MCPSource {
		return func() ([]agent.MCPServer, error) {
			registered, err := catalog.Servers(ctx, mcpregistry.Scope(scope))
			servers := make([]agent.MCPServer, 0, len(registered))
			for _, server := range registered {
				servers = append(servers, agent.MCPServer{Name: server.Name, Type: server.Type, URL: server.URL, Command: server.Command, Args: server.Args, Env: server.Env, Headers: server.Headers, Disabled: server.Disabled, Unused: server.Unused, OAuth: server.OAuth, AlwaysLoad: server.AlwaysLoad})
			}
			return servers, err
		}
	}
}

// DeclareServers declares the MCP servers alpha and beta in store and gives both to the agent named agentName.
func DeclareServers(tb testing.TB, store *state.State, agentName string) {
	tb.Helper()
	if err := store.AddMCPServers([]mcp.Record{
		{Name: "alpha", Transport: agent.TransportStdio, Command: "alpha-bin", Status: mcp.StatusPending},
		{Name: "beta", Transport: agent.TransportStdio, Command: "beta-bin", Status: mcp.StatusPending},
	}); err != nil {
		tb.Fatal(err)
	}
	for _, server := range []string{"alpha", "beta"} {
		if err := store.SetMCPAgentUse(agentName, server, true); err != nil {
			tb.Fatal(err)
		}
	}
}

// Agents returns a store that holds only the agent spec describes. A non-empty profiles is the content of its MCP profiles file.
func Agents(tb testing.TB, spec agent.CreateSpec, profiles string) *agent.Store {
	tb.Helper()
	store := agent.NewStore(tb.TempDir())
	created, err := store.Create(spec)
	if err != nil {
		tb.Fatal(err)
	}
	if profiles == "" {
		return store
	}
	if err := os.WriteFile(filepath.Join(created.Home, "mcp-profiles.json"), []byte(profiles), profilesMode); err != nil {
		tb.Fatal(err)
	}
	return store
}

// Read returns the workspace written into folder.
func Read(tb testing.TB, folder string) backendfixture.Workspace {
	tb.Helper()
	raw, err := fs.ReadFile(os.DirFS(folder), backendfixture.WorkspaceFile)
	if err != nil {
		tb.Fatal(err)
	}
	var written backendfixture.Workspace
	if err := json.Unmarshal(raw, &written); err != nil {
		tb.Fatal(err)
	}
	return written
}

// ServerNames returns the MCP servers written into folder, without the one of herrscher itself.
func ServerNames(tb testing.TB, folder string) []string {
	tb.Helper()
	servers := Read(tb, folder).Servers
	names := make([]string, 0, len(servers))
	for idx := range servers {
		if name := servers[idx].Name; name != agent.SelfToolsServer {
			names = append(names, name)
		}
	}
	return names
}

// ServesSelfTools tells whether the MCP server of herrscher itself is written into folder.
func ServesSelfTools(tb testing.TB, folder string) bool {
	tb.Helper()
	return slices.ContainsFunc(Read(tb, folder).Servers, func(server backendfixture.WorkspaceServer) bool {
		return server.Name == agent.SelfToolsServer
	})
}

// Worktrees makes the working copies of this machine for a test instance.
func Worktrees() *worktree.Worktreer {
	return worktree.NewWorktreer(clitext.NewMessages(), "inst")
}
