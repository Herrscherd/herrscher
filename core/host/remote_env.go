package host

import (
	"github.com/Herrscherd/herrscher/core/agentlaunch"
)

func remoteBridgeEnvNames() []string {
	return []string{agentlaunch.EnvCapabilities, EnvSelfToolsBytes, EnvSelfToolsExpose, agentlaunch.EnvContextDelta, agentlaunch.EnvStablePrefix}
}
