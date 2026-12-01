package rtk

import "strings"

const shellSyntax = ";&|`$<>()\\\"'*?[]{}~#\n\r"

// Plan is a command that can be condensed: the argv to run as written and the rtk pipe filter that condenses its output.
type Plan struct {
	Filter string
	Argv   []string
}

func rgRefused() []string {
	return []string{"--pre", "--pre-glob", "--hostname-bin"}
}

func findRefused() []string {
	return []string{"-exec", "-execdir", "-ok", "-okdir", "-delete", "-fprint", "-fprint0", "-fprintf", "-fls"}
}

func gitRefused() []string {
	return []string{"-c", "-C", "-P", "--paginate", "--output", "--ext-diff", "--textconv", "--exec-path", "--show-signature"}
}

// PlanFor returns the condensed plan of a command that is one simple command with no shell syntax, runs a read-only program with none of its refused flags, and has an rtk filter. Anything else returns false and runs as written.
func PlanFor(command string) (Plan, bool) {
	if strings.ContainsAny(command, shellSyntax) {
		return Plan{}, false
	}
	argv := strings.Fields(command)
	if len(argv) == 0 {
		return Plan{}, false
	}
	filter, ok := filterFor(argv[0], argv[1:])
	if !ok {
		return Plan{}, false
	}
	return Plan{Filter: filter, Argv: argv}, true
}

func filterFor(program string, args []string) (string, bool) {
	switch program {
	case "rg":
		return "rg", noneOf(args, rgRefused())
	case "grep":
		return "grep", true
	case "find":
		return "find", noneOf(args, findRefused())
	case "git":
		return gitFilter(args)
	}
	return "", false
}

func gitFilter(args []string) (string, bool) {
	if len(args) == 0 || !noneOf(args[1:], gitRefused()) {
		return "", false
	}
	switch args[0] {
	case "status":
		return "git-status", true
	case "log":
		return "git-log", true
	case "diff":
		return "git-diff", true
	}
	return "", false
}

func noneOf(args, refused []string) bool {
	for _, arg := range args {
		for _, flag := range refused {
			if arg == flag || strings.HasPrefix(arg, flag+"=") {
				return false
			}
		}
	}
	return true
}
