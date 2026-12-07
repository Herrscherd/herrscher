package clitext

// AgentSelfBinUnnamed is the warning on the daemon's standard error when its binary cannot name itself, so its sessions materialize with no approval hook.
const AgentSelfBinUnnamed = "cli.agent.self_bin_unnamed"

func agentKeys() map[Key][]string {
	return map[Key][]string{
		AgentSelfBinUnnamed: {ParamErr},
	}
}
