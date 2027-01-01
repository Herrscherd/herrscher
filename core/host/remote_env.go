package host

import (
	"github.com/Herrscherd/herrscher/core/agentlaunch"
	"github.com/Herrscherd/herrscher/core/agenttools"
)

func remoteBridgeEnvNames() []string {
	return []string{agentlaunch.EnvCapabilities, agenttools.EnvSelfToolsBytes, agenttools.EnvSelfToolsExpose, agentlaunch.EnvContextDelta, agentlaunch.EnvStablePrefix}
}
