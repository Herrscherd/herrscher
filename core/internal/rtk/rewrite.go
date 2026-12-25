package rtk

import (
	"os"
	"os/exec"
	"strings"

	"github.com/Herrscherd/herrscher/core/internal/shellquote"
)

// The words of the command that condenses another one: `condense --filter <filter> -- <command>`.
const (
	CondenseVerb   = "condense"
	CondenseFilter = "filter"
	CondenseSplit  = "--"
)

// Rewrite returns the command that runs the given one condensed. It returns false when rtk does not condense it, is not installed, or when the operator's own settings govern it already.
func Rewrite(command string) (string, bool) {
	plan, ok := PlanFor(command)
	if !ok {
		return "", false
	}
	cwd, home := settingsDirs()
	if HasUserHook(cwd, home) || GovernedByRule(command, cwd, home) {
		return "", false
	}
	if _, err := exec.LookPath(Binary); err != nil {
		return "", false
	}
	self, err := os.Executable()
	if err != nil {
		return "", false
	}
	return condensed(self, plan), true
}

func condensed(self string, plan Plan) string {
	words := []string{shellquote.Word(self), CondenseVerb, "--" + CondenseFilter, shellquote.Word(plan.Filter), CondenseSplit}
	for _, arg := range plan.Argv {
		words = append(words, shellquote.Word(arg))
	}
	return strings.Join(words, " ")
}

func settingsDirs() (string, string) {
	cwd, err := os.Getwd()
	if err != nil {
		cwd = ""
	}
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	return cwd, home
}
