package host

import (
	"context"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher/core/health"
	"github.com/Herrscherd/herrscher/core/internal/rtk"
)

const (
	hookFlagRTK     = "--rtk"
	toolBash        = "Bash"
	inputCommand    = "command"
	condenseVerb    = "condense"
	condenseFilter  = "--filter"
	condenseSplit   = "--"
	shellQuoteEnd   = `'\''`
	shellQuoteStart = "'"
)

// HookOptions are the switches the materialized approval hook was written with.
type HookOptions struct {
	RTK bool
}

// ParseHookOptions reads the switches the hook command carries after `approve hook`.
func ParseHookOptions(args []string) HookOptions {
	return HookOptions{RTK: slices.Contains(args, hookFlagRTK)}
}

const decisionAllow = "allow"

type commandRewriter func(command string) (string, bool)

func rtkRewriter(enabled bool) commandRewriter {
	if !enabled {
		return nil
	}
	return func(command string) (string, bool) {
		plan, ok := rtk.PlanFor(command)
		if !ok {
			return "", false
		}
		paths := claudeSettingsPaths()
		if rtk.HasUserHook(paths...) || rtk.GovernedByRule(command, paths...) {
			return "", false
		}
		if _, err := exec.LookPath(rtk.Binary); err != nil {
			return "", false
		}
		self, err := os.Executable()
		if err != nil {
			return "", false
		}
		return condenseCommand(self, plan), true
	}
}

func condenseCommand(self string, plan rtk.Plan) string {
	words := []string{shellQuote(self), condenseVerb, condenseFilter, shellQuote(plan.Filter), condenseSplit}
	for _, arg := range plan.Argv {
		words = append(words, shellQuote(arg))
	}
	return strings.Join(words, " ")
}

func shellQuote(word string) string {
	return shellQuoteStart + strings.ReplaceAll(word, "'", shellQuoteEnd) + shellQuoteStart
}

func claudeSettingsPaths() []string {
	cwd, err := os.Getwd()
	if err != nil {
		cwd = ""
	}
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	return rtk.SettingsPaths(cwd, home)
}

func measuredRTK() health.RTK {
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	status := rtk.Probe(context.Background(), exec.LookPath, rtk.SettingsPaths("", home)...)
	return health.RTK{Present: status.Present, Version: status.Version, UserHook: status.UserHook}
}

func decisionInput(rewrite commandRewriter, payload hookInput, decision string) map[string]any {
	if decision != decisionAllow {
		return nil
	}
	return updatedInput(payload, rewriteCommand(rewrite, payload))
}

func rewriteCommand(rewrite commandRewriter, payload hookInput) string {
	if rewrite == nil || payload.ToolName != toolBash {
		return ""
	}
	command, isString := payload.ToolInput[inputCommand].(string)
	if !isString {
		return ""
	}
	rewritten, ok := rewrite(command)
	if !ok {
		return ""
	}
	return rewritten
}

func updatedInput(payload hookInput, rewritten string) map[string]any {
	if rewritten == "" {
		return nil
	}
	input := make(map[string]any, len(payload.ToolInput))
	for key, value := range payload.ToolInput {
		input[key] = value
	}
	input[inputCommand] = rewritten
	return input
}
