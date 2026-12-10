package agent

import "time"

// SelfToolsServer is the name of the MCP server that gives a session its own daemon's verbs.
const SelfToolsServer = "herrscher"

const mcpVerbArg = "mcp"

// SelfToolsCallWait is how long one self tool call may last: long enough for the operator to answer the question a refused verb becomes.
const SelfToolsCallWait = HookWait + selfToolsLongestVerb

const selfToolsLongestVerb = 20 * time.Minute
