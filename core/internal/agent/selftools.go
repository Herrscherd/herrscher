package agent

import "time"

// SelfToolsServer is the name of the MCP server that gives a session its own daemon's verbs.
const SelfToolsServer = "herrscher"

const mcpVerbArg = "mcp"

// SelfToolsCallWait is how long one self tool call may last: long enough for the operator to answer the question a refused verb becomes.
const SelfToolsCallWait = HookWait + selfToolsLongestVerb

const selfToolsLongestVerb = 20 * time.Minute

func selfToolsForwardedEnv() []string {
	return []string{
		"HERRSCHER_COMMAND_SOCKET",
		"HERRSCHER_SESSION",
		"HERRSCHER_SESSION_TOKEN",
		"HERRSCHER_ENV_FILE",
		"HERRSCHER_INSTANCE_ID",
		"HERRSCHER_STATE_DIR",
		"XDG_RUNTIME_DIR",
		"XDG_CONFIG_HOME",
		"LANG",
		"HERRSCHER_SELF_TOOLS_EXPOSE",
		"HOME",
		"PATH",
	}
}
