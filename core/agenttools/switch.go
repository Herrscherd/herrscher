// Package agenttools is what a session's agent runs of herrscher: the MCP server of its worktree, and the hooks, headers, relay and worktree orders its CLI calls.
package agenttools

import (
	"context"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/approval"
)

// EnvSelfTools switches off the herrscher MCP server a session gets in its worktree when set to a false spelling.
const EnvSelfTools = "HERRSCHER_SELF_TOOLS"

// Provision writes the self tools of a session in its worktree.
type Provision func(ctx context.Context, session string) error

// Provisioner returns refresh, nil when the operator switched the self tools off.
func Provisioner(getenv func(string) string, configured config.Config, refresh Provision) Provision {
	if !enabled(getenv, configured) {
		return nil
	}
	return refresh
}

// Workspaces is how the worktrees of the sessions are prepared under the operator's settings.
func Workspaces(getenv func(string) string, configured config.Config) agent.Workspaces {
	return sessionWorkspaces(!enabled(getenv, configured))
}

func sessionWorkspaces(selfToolsOff bool) agent.Workspaces {
	return agent.Workspaces{SelfToolsOff: selfToolsOff, HookWait: approval.HookWait}
}

func enabled(getenv func(string) string, configured config.Config) bool {
	switch strings.ToLower(strings.TrimSpace(getenv(EnvSelfTools))) {
	case "0", "false", "off", "no":
		return false
	case "":
		return !configured.SelfToolsOff()
	default:
		return true
	}
}

// SelfToolsCallWait is how long a self tool waits for the daemon: long enough for the operator to answer the question a refused verb becomes.
func SelfToolsCallWait() time.Duration {
	return agent.SelfToolsCallWait(approval.HookWait)
}

// EnvSelfToolsExpose picks how many verbs get a tool of their own: core or all.
const EnvSelfToolsExpose = "HERRSCHER_SELF_TOOLS_EXPOSE"

// EnvSelfToolsBytes carries the weight of the self tools declarations down to the bridge, which reports it in each turn's context sizes.
const EnvSelfToolsBytes = "HERRSCHER_SELF_TOOLS_BYTES"
