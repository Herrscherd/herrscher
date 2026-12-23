// Package route holds the command names that serve a command line at start, and decides which of them serves it.
package route

import "slices"

// Target is the handler that serves a command line at start. Resolve returns exactly one.
type Target uint8

// Targets are the handlers a command line can be routed to.
const (
	TargetManage Target = iota + 1
	TargetStart
	TargetWorktreeFacade
	TargetVerb
	TargetTerminal
	TargetForwarded
)

// ClientNames are the first words of the commands the client runs itself, through the tree or outside it.
func ClientNames() []string {
	return slices.Concat(manageNames(), startNames(), verbNames())
}

func manageNames() []string {
	return []string{"setup", "plugin", "update", "install"}
}

func startNames() []string {
	return []string{"bridge", "serve", "plugin-host"}
}

func verbNames() []string {
	return []string{"worktree", "attach", "session", "agent", "host", "approve", "condense", "role", "memory", "models", "service", "health", "usage", "vault", "whoami", "mcp"}
}

// Worktree subcommands served by the facade rather than the registry.
const (
	WorktreeSubCreate      = "create"
	WorktreeSubPreExisting = "pre-existing"
	WorktreeSubRemove      = "remove"
	WorktreeSubMove        = "move"
	WorktreeSubMaterialize = "materialize"
)

func worktreeFacades() []string {
	return []string{WorktreeSubCreate, WorktreeSubPreExisting, WorktreeSubRemove, WorktreeSubMove, WorktreeSubMaterialize}
}

// ManageNames lists the command names served by the manage handlers.
func ManageNames() []string { return manageNames() }

// StartNames lists the command names that start a long-running process.
func StartNames() []string { return startNames() }

// VerbNames lists the command names served by a registry verb handler, worktree included.
func VerbNames() []string { return verbNames() }

// WorktreeFacades lists the worktree subcommands served by the facade rather than the registry.
func WorktreeFacades() []string { return worktreeFacades() }

// Resolve returns the handler for cmd. terminal reports whether a family is a terminal connector.
func Resolve(cmd string, args []string, terminal func(family string) bool) Target {
	switch {
	case slices.Contains(manageNames(), cmd):
		return TargetManage
	case slices.Contains(startNames(), cmd):
		return TargetStart
	case cmd == "worktree" && len(args) > 0 && slices.Contains(worktreeFacades(), args[0]):
		return TargetWorktreeFacade
	case slices.Contains(verbNames(), cmd):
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
