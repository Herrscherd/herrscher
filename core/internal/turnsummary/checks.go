package turnsummary

import (
	"path"
	"strings"
	"unicode/utf8"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/timeline"
)

const (
	checkScript = "scripts/check.sh"
	checkTarget = "check"
	lintTarget  = "lint"
	makeProgram = "make"
	chainSeps   = "&|;\n\r"
)

// CheckState is how a check run ended, or that it has not ended yet.
type CheckState string

// The states a check run goes through.
const (
	CheckRunning CheckState = "running"
	CheckPassed  CheckState = "passed"
	CheckFailed  CheckState = "failed"
)

// Check is the check a session last ran: the part of its command that launches the check, and how that run ended.
type Check struct {
	Command string
	State   CheckState
}

// CheckRuns follows the shell calls of one session and keeps the last one that launches a check.
type CheckRuns struct {
	last *checkRun
}

type checkRun struct {
	id      string
	command string
	state   CheckState
}

// Observe takes one transition of a shell call, its command masked and bounded as the daemon receives it.
func (r *CheckRuns) Observe(call contracts.ToolCall) {
	switch call.State {
	case contracts.ToolCallStarted:
		r.start(call)
	case contracts.ToolCallSucceeded:
		r.finish(call.ID, CheckPassed)
	case contracts.ToolCallFailed:
		r.finish(call.ID, CheckFailed)
	}
}

// Current returns the last check, false when no shell call of the session launched one or its command is unclear.
func (r *CheckRuns) Current() (Check, bool) {
	if r.last == nil {
		return Check{}, false
	}
	return Check{Command: r.last.command, State: r.last.state}, true
}

// EndTurn forgets a check still running when its turn ends; a check that already has a result stays until the next check starts.
func (r *CheckRuns) EndTurn() {
	if r.last != nil && r.last.state == CheckRunning {
		r.last = nil
	}
}

func (r *CheckRuns) start(call contracts.ToolCall) {
	if mayBeTruncated(call.Command) {
		r.last = nil
		return
	}
	if command, ok := checkCommand(call.Command); ok {
		r.last = &checkRun{id: call.ID, command: command, state: CheckRunning}
	}
}

func (r *CheckRuns) finish(id string, state CheckState) {
	if r.last != nil && r.last.id == id {
		r.last.state = state
	}
}

func mayBeTruncated(command string) bool {
	return len(command) > timeline.MaxCommandBytes-utf8.UTFMax
}

func checkCommand(command string) (string, bool) {
	script, wrapped := unwrapShell(command)
	if !wrapped {
		script = command
	}
	outside, closed := outsideQuotes(script)
	if !closed || !plainChain(outside) {
		return "", false
	}
	var found []string
	for _, part := range chainParts(script) {
		if runsCheck(part) {
			found = append(found, strings.TrimSpace(part))
		}
	}
	if len(found) != 1 {
		return "", false
	}
	return found[0], true
}

func chainParts(script string) []string {
	var parts []string
	var reader quoteReader
	start := 0
	for offset, char := range script {
		if reader.quote == 0 && !reader.escaped && strings.ContainsRune(chainSeps, char) {
			parts = append(parts, script[start:offset])
			start = offset + utf8.RuneLen(char)
		}
		reader.read(char)
	}
	return append(parts, script[start:])
}

func runsCheck(part string) bool {
	words := skipAssignments(strings.Fields(part))
	if len(words) == 0 {
		return false
	}
	if path.Clean(words[0]) == checkScript {
		return true
	}
	args := words[1:]
	return path.Base(words[0]) == makeProgram && (hasPrefix(args, checkTarget) || hasPrefix(args, lintTarget))
}
