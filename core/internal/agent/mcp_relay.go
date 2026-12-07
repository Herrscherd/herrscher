package agent

const relayVerb = "relay"

func relayForwardedEnv() []string {
	return []string{"HERRSCHER_SESSION", "HERRSCHER_SESSION_TOKEN"}
}

func relayServers(servers []MCPServer, herrscherBin string, forwarded []string) []MCPServer {
	relayed := make([]MCPServer, 0, len(servers))
	for idx := range servers {
		if servers[idx].OAuth && !servers[idx].Stdio() {
			relayed = append(relayed, relayEntry(servers[idx], herrscherBin, forwarded))
			continue
		}
		relayed = append(relayed, servers[idx])
	}
	return relayed
}

func relayEntry(server MCPServer, herrscherBin string, forwarded []string) MCPServer {
	return MCPServer{
		Name:       server.Name,
		Type:       TransportStdio,
		Command:    herrscherBin,
		Args:       []string{mcpVerbArg, relayVerb, server.Name, server.URL},
		OAuth:      true,
		ForwardEnv: forwarded,
	}
}
