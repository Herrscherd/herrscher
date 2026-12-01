package host

func remoteBridgeEnvNames() []string {
	return []string{EnvCapabilities, EnvSelfToolsBytes, EnvSelfToolsExpose, EnvContextDelta, EnvStablePrefix}
}
