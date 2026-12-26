package turnsummary

import (
	"path"
	"slices"
	"strings"
	"unicode"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// TestRuns follows the shell calls of one turn and keeps the last one that runs tests.
type TestRuns struct {
	last *testRun
}

type testRun struct {
	id      string
	command string
	state   contracts.ToolCallState
}

// Observe takes one transition of a shell call, its command given whole and masked when it starts.
func (r *TestRuns) Observe(call contracts.ToolCall) {
	switch call.State {
	case contracts.ToolCallStarted:
		if launchesTests(call.Command) {
			r.last = &testRun{id: call.ID, command: call.Command}
		}
	case contracts.ToolCallSucceeded, contracts.ToolCallFailed:
		if r.last != nil && r.last.id == call.ID {
			r.last.state = call.State
		}
	}
}

// Verdict reads the outcome of the last test run, empty when the turn did not end cleanly or the run's result says nothing about the tests.
func (r *TestRuns) Verdict(endedCleanly bool) contracts.TestsVerdict {
	if !endedCleanly || r.last == nil {
		return ""
	}
	return verdictOf(r.last.command, r.last.state)
}

func verdictOf(command string, state contracts.ToolCallState) contracts.TestsVerdict {
	script, wrapped := unwrapShell(command)
	if !wrapped {
		script = command
	}
	if !plainChain(script) {
		return ""
	}
	ran, others := countRuns(script)
	switch {
	case state == contracts.ToolCallSucceeded && ran > 0:
		return contracts.TestsPassed
	case state == contracts.ToolCallFailed && ran > 0 && others == 0:
		return contracts.TestsFailed
	}
	return ""
}

func launchesTests(command string) bool {
	return slices.ContainsFunc(commandParts(unquoted(command)), runsTests)
}

func countRuns(script string) (int, int) {
	ran, others := 0, 0
	for _, part := range commandParts(script) {
		words := skipAssignments(strings.Fields(part))
		switch {
		case len(words) > 0 && words[0] == "cd":
		case runsTests(part):
			ran++
		default:
			others++
		}
	}
	return ran, others
}

func plainChain(script string) bool {
	return !strings.ContainsAny(script, "|;\n\r") && !strings.Contains(strings.ReplaceAll(script, "&&", ""), "&")
}

func commandParts(script string) []string {
	return strings.FieldsFunc(script, func(r rune) bool {
		return strings.ContainsRune("&|;\n\r", r)
	})
}

func unquoted(command string) string {
	return strings.Map(func(r rune) rune {
		if r == '\'' || r == '"' {
			return ' '
		}
		return r
	}, command)
}

func unwrapShell(command string) (string, bool) {
	program, rest := cutWord(strings.TrimSpace(command))
	if !isShell(path.Base(program)) {
		return "", false
	}
	flag, script := cutWord(rest)
	if !isCommandFlag(flag) {
		return "", false
	}
	return quotedScript(strings.TrimSpace(script))
}

func isShellWrapper(words []string) bool {
	return len(words) >= 3 && isShell(path.Base(words[0])) && isCommandFlag(words[1])
}

func cutWord(text string) (string, string) {
	end := strings.IndexFunc(text, unicode.IsSpace)
	if end < 0 {
		return text, ""
	}
	return text[:end], strings.TrimLeftFunc(text[end:], unicode.IsSpace)
}

func quotedScript(arg string) (string, bool) {
	switch {
	case arg == "":
		return "", false
	case arg[0] == '\'':
		return enclosed(arg, '\'', "")
	case arg[0] == '"':
		return enclosed(arg, '"', "$`")
	case strings.ContainsAny(arg, " \t\"'"):
		return "", false
	}
	return arg, true
}

func enclosed(arg string, quote byte, expansions string) (string, bool) {
	last := len(arg) - 1
	if last < 1 || arg[last] != quote {
		return "", false
	}
	inner := arg[1:last]
	if strings.IndexByte(inner, quote) >= 0 || strings.ContainsAny(inner, expansions) {
		return "", false
	}
	return inner, true
}

func isShell(name string) bool {
	switch name {
	case "sh", "bash", "zsh", "dash":
		return true
	}
	return false
}

func isCommandFlag(flag string) bool {
	return len(flag) > 1 && flag[0] == '-' && flag[1] != '-' && strings.ContainsRune(flag, 'c')
}

func skipAssignments(words []string) []string {
	for len(words) > 0 && isAssignment(words[0]) {
		words = words[1:]
	}
	return words
}

func isAssignment(word string) bool {
	name, _, found := strings.Cut(word, "=")
	return found && name != "" && !strings.ContainsFunc(name, notIdentifier)
}

func notIdentifier(r rune) bool {
	return r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r)
}

func runsTests(part string) bool {
	words := skipAssignments(strings.Fields(part))
	if isShellWrapper(words) {
		words = skipAssignments(words[2:])
	}
	if len(words) > 0 && (words[0] == "npx" || words[0] == "bunx") {
		words = words[1:]
	}
	if len(words) == 0 {
		return false
	}
	return isRunner(path.Base(words[0]), words[1:])
}

func isRunner(name string, args []string) bool {
	switch name {
	case "vitest", "jest", "pytest", "phpunit":
		return true
	case "python", "python3":
		return hasPrefix(args, "-m", "pytest")
	}
	for _, sub := range subcommands(name) {
		if hasPrefix(args, sub...) {
			return true
		}
	}
	return false
}

func subcommands(name string) [][]string {
	switch name {
	case "cargo":
		return [][]string{{"test"}, {"nextest"}}
	case "go", "mvn", "gradle", "gradlew", "dotnet", "make":
		return [][]string{{"test"}}
	case "npm", "pnpm", "yarn", "bun":
		return [][]string{{"test"}, {"run", "test"}}
	}
	return nil
}

func hasPrefix(args []string, prefix ...string) bool {
	return len(args) >= len(prefix) && slices.Equal(args[:len(prefix)], prefix)
}
