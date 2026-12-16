// Package route decides which handler serves a command line at start.
package route

// Target is a handler a command line can reach at start.
type Target uint8

// Targets lists the handlers a command line can reach at start, in the order they are tried.
const (
	TargetManage Target = iota + 1
	TargetStart
	TargetWorktreeFacade
	TargetVerb
	TargetTerminal
	TargetForwarded
)

// Resolve returns the handler for cmd. terminal reports whether a family is a terminal connector, and facade whether a worktree subcommand is served by the facade.
func Resolve(cmd string, args []string, terminal func(family string) bool, facade func(sub string) bool) Target {
	switch cmd {
	case "setup", "plugin", "update", "install":
		return TargetManage
	case "bridge", "serve", "plugin-host":
		return TargetStart
	case "worktree":
		if len(args) > 0 && facade(args[0]) {
			return TargetWorktreeFacade
		}
		return TargetVerb
	case "session", "agent", "account", "host", "approve", "condense", "role", "memory", "models", "service", "health", "usage", "vault", "whoami", "connect", "mcp", "proxy":
		return TargetVerb
	}
	if terminal(cmd) {
		return TargetTerminal
	}
	return TargetForwarded
}

func (t Target) String() string {
	switch t {
	case TargetManage:
		return "manage"
	case TargetStart:
		return "start"
	case TargetWorktreeFacade:
		return "worktree-facade"
	case TargetVerb:
		return "verb"
	case TargetTerminal:
		return "terminal"
	case TargetForwarded:
		return "forwarded"
	}
	return "unknown"
}
