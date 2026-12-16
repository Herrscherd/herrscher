package route

import "slices"

// Target is the handler a command line is routed to at start.
type Target uint8

const (
	TargetManage Target = iota + 1
	TargetStart
	TargetWorktreeFacade
	TargetVerb
	TargetTerminal
	TargetForwarded
)

var startVerbs = []string{"bridge", "serve", "plugin-host"}

var manageVerbs = []string{"setup", "plugin", "update", "install"}

var verbs = []string{
	"session", "agent", "account", "host", "approve", "condense", "role", "memory", "models",
	"service", "health", "usage", "vault", "whoami", "connect", "mcp", "proxy",
}

// Resolve returns the handler for cmd. terminal reports whether cmd is a terminal connector family and facade whether a worktree subcommand is served by the facade.
func Resolve(cmd string, args []string, terminal func(family string) bool, facade func(sub string) bool) Target {
	switch {
	case slices.Contains(manageVerbs, cmd):
		return TargetManage
	case slices.Contains(startVerbs, cmd):
		return TargetStart
	case cmd == "worktree":
		if len(args) > 0 && facade(args[0]) {
			return TargetWorktreeFacade
		}
		return TargetVerb
	case slices.Contains(verbs, cmd):
		return TargetVerb
	case terminal(cmd):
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
