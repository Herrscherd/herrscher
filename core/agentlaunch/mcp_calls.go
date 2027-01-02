package agentlaunch

import (
	"context"
	"path/filepath"
	"time"

	"github.com/Herrscherd/herrscher/core/bridge"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpcalls"
	"github.com/Herrscherd/herrscher/core/statedir"
)

const mcpCallsDir = "mcp-calls"

func mcpCallStore(statePath string) mcpcalls.Store {
	return mcpcalls.Store{Dir: filepath.Join(statedir.Usage(statePath), mcpCallsDir), Now: time.Now}
}

// MCPCalls is the sink where the bridge of the session named session records the MCP calls it starts. Each call is kept under the session.
func MCPCalls(statePath, session string) bridge.MCPCallSink {
	return sessionMCPCalls{store: mcpCallStore(statePath), session: session}
}

// MCPCallsReader reads the MCP calls written at since or later, up to now, with the names of the day files it could not read.
func MCPCallsReader(statePath string) func(since, now time.Time) ([]mcpcalls.Call, []string, error) {
	return mcpCallStore(statePath).Calls
}

type sessionMCPCalls struct {
	store   mcpcalls.Store
	session string
}

func (s sessionMCPCalls) Record(ctx context.Context, started []bridge.MCPCall) error {
	calls := make([]mcpcalls.Call, 0, len(started))
	for _, call := range started {
		calls = append(calls, mcpcalls.Call{Time: call.Time, Tool: call.Tool, Count: call.Count, Agent: call.Agent, Session: s.session, Turn: call.Turn})
	}
	return s.store.Record(ctx, calls)
}
