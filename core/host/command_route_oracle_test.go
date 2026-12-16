package host

import "slices"

func routeTargetOf(cmd string, args []string) string {
	switch cmd {
	case "setup", "plugin", "update", "install":
		return "manage"
	case "bridge", "serve", "plugin-host":
		return "start"
	case "worktree":
		if len(args) > 0 && IsWorktreeFacadeSub(args[0]) {
			return "worktree-facade"
		}
		return "verb"
	case "session", "agent", "account", "host", "approve", "condense", "role", "memory", "models", "service", "health", "usage", "vault", "whoami", "connect", "mcp", "proxy":
		return "verb"
	}
	if slices.Contains(terminalFamilies(), cmd) {
		return "terminal"
	}
	return "forwarded"
}

func terminalFamilies() []string {
	var families []string
	for _, connector := range TerminalConnectors() {
		families = append(families, connector.Family())
	}
	return families
}
