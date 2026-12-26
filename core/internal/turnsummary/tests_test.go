package turnsummary_test

import (
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/turnsummary"
	"github.com/Herrscherd/herrscher/core/timeline"
)

func shellCall(id, command string, outcome contracts.ToolCallState) []contracts.ToolCall {
	return []contracts.ToolCall{
		{ID: id, Tool: "shell", State: contracts.ToolCallStarted, Command: command},
		{ID: id, Tool: "shell", State: outcome},
	}
}

func verdictOfCalls(calls ...[]contracts.ToolCall) contracts.TestsVerdict {
	var runs turnsummary.TestRuns
	for _, call := range calls {
		for i := range call {
			runs.Observe(call[i])
		}
	}
	return runs.Verdict(true)
}

func verdictOfRun(t *testing.T, command string, outcome contracts.ToolCallState) contracts.TestsVerdict {
	t.Helper()
	return verdictOfCalls(shellCall("1", command, outcome))
}

func TestAPassingTestRunIsPassed(t *testing.T) {
	if got := verdictOfRun(t, "go test ./...", contracts.ToolCallSucceeded); got != contracts.TestsPassed {
		t.Fatalf("verdict %q, want passed", got)
	}
}

func TestAFailingTestRunIsFailed(t *testing.T) {
	if got := verdictOfRun(t, "cargo test --workspace", contracts.ToolCallFailed); got != contracts.TestsFailed {
		t.Fatalf("verdict %q, want failed", got)
	}
}

func TestEachKnownRunnerIsRecognised(t *testing.T) {
	commands := []string{
		"go test ./core/...",
		"cargo test",
		"cargo nextest run",
		"npm test",
		"pnpm test",
		"yarn test",
		"bun test",
		"npm run test",
		"vitest run",
		"jest --ci",
		"pytest -q",
		"python -m pytest",
		"phpunit",
		"mvn test",
		"gradle test",
		"./gradlew test",
		"make test",
		"dotnet test",
		"npx vitest",
		"bunx jest",
	}
	for _, command := range commands {
		if got := verdictOfRun(t, command, contracts.ToolCallSucceeded); got != contracts.TestsPassed {
			t.Errorf("%q verdict %q, want passed", command, got)
		}
	}
}

func TestAPathedRunnerCountsByItsBaseName(t *testing.T) {
	if got := verdictOfRun(t, "node_modules/.bin/vitest run", contracts.ToolCallSucceeded); got != contracts.TestsPassed {
		t.Fatalf("verdict %q, want passed", got)
	}
}

func TestCommandsThatOnlyMentionATestRunnerAreNotTestRuns(t *testing.T) {
	commands := []string{
		"echo go test",
		`git commit -m "go test"`,
		`grep "go test" notes.txt`,
		"go build ./...",
		"go vet ./...",
	}
	for _, command := range commands {
		if got := verdictOfRun(t, command, contracts.ToolCallFailed); got != "" {
			t.Errorf("%q verdict %q, want none", command, got)
		}
	}
}

func TestCdAndEnvironmentAssignmentsBeforeTheRunAreIgnored(t *testing.T) {
	if got := verdictOfRun(t, "cd core && CGO_ENABLED=0 go test ./...", contracts.ToolCallSucceeded); got != contracts.TestsPassed {
		t.Fatalf("verdict %q, want passed", got)
	}
}

func TestAChainOfAndAndsPassesWhenTheCallSucceeds(t *testing.T) {
	if got := verdictOfRun(t, "go vet ./... && go test ./...", contracts.ToolCallSucceeded); got != contracts.TestsPassed {
		t.Fatalf("verdict %q, want passed", got)
	}
}

func TestAFailedChainWithAnotherCommandGivesNoVerdict(t *testing.T) {
	if got := verdictOfRun(t, "go vet ./... && go test ./...", contracts.ToolCallFailed); got != "" {
		t.Fatalf("verdict %q, want none", got)
	}
}

func TestAFailedChainOfCdAndTestIsFailed(t *testing.T) {
	if got := verdictOfRun(t, "cd core && go test ./...", contracts.ToolCallFailed); got != contracts.TestsFailed {
		t.Fatalf("verdict %q, want failed", got)
	}
}

func TestSeparatorsOtherThanAndAndGiveNoVerdict(t *testing.T) {
	commands := []string{
		"go test ./... | tail",
		"go test ./... ; echo done",
		"go test ./... || true",
		"go test ./... & echo done",
		"go test ./...\necho done",
	}
	for _, command := range commands {
		for _, outcome := range []contracts.ToolCallState{contracts.ToolCallSucceeded, contracts.ToolCallFailed} {
			if got := verdictOfRun(t, command, outcome); got != "" {
				t.Errorf("%q with outcome %v verdict %q, want none", command, outcome, got)
			}
		}
	}
}

func TestAnUnfinishedTestRunGivesNoVerdict(t *testing.T) {
	calls := [][]contracts.ToolCall{
		shellCall("1", "go test ./...", contracts.ToolCallSucceeded),
		{{ID: "2", Tool: "shell", State: contracts.ToolCallStarted, Command: "go test ./core/..."}},
	}
	if got := verdictOfCalls(calls[0], calls[1]); got != "" {
		t.Fatalf("verdict %q, want none", got)
	}
}

func TestTheLastTestRunDecides(t *testing.T) {
	if got := verdictOfCalls(shellCall("1", "go test ./...", contracts.ToolCallSucceeded), shellCall("2", "go test ./core", contracts.ToolCallFailed)); got != contracts.TestsFailed {
		t.Fatalf("verdict %q, want failed", got)
	}
}

func TestAFinishedCallWithAnotherIDDoesNotDecide(t *testing.T) {
	calls := []contracts.ToolCall{
		{ID: "1", Tool: "shell", State: contracts.ToolCallStarted, Command: "go test ./..."},
		{ID: "9", Tool: "shell", State: contracts.ToolCallSucceeded},
	}
	if got := verdictOfCalls(calls); got != "" {
		t.Fatalf("verdict %q, want none", got)
	}
}

func TestANonTestCallAfterATestRunKeepsItsVerdict(t *testing.T) {
	calls := append(shellCall("1", "go test ./...", contracts.ToolCallSucceeded), shellCall("2", "ls", contracts.ToolCallSucceeded)...)
	if got := verdictOfCalls(calls); got != contracts.TestsPassed {
		t.Fatalf("verdict %q, want passed", got)
	}
}

func TestAnInterruptedOrFailedTurnGivesNoVerdict(t *testing.T) {
	var runs turnsummary.TestRuns
	for _, transition := range shellCall("1", "go test ./...", contracts.ToolCallSucceeded) {
		runs.Observe(transition)
	}
	if got := runs.Verdict(false); got != "" {
		t.Fatalf("verdict %q, want none when the turn did not end cleanly", got)
	}
}

func TestSingleQuotedWrapperIsReadAsItsScript(t *testing.T) {
	if got := verdictOfRun(t, "/usr/bin/zsh -lc 'cd core && go test ./...'", contracts.ToolCallSucceeded); got != contracts.TestsPassed {
		t.Fatalf("verdict %q, want passed", got)
	}
}

func TestDoubleQuotedWrapperIsReadAsItsScript(t *testing.T) {
	if got := verdictOfRun(t, `bash -lc "go test ./..."`, contracts.ToolCallFailed); got != contracts.TestsFailed {
		t.Fatalf("verdict %q, want failed", got)
	}
}

func TestBareWordWrapperIsReadAsItsScript(t *testing.T) {
	if got := verdictOfRun(t, "sh -c vitest", contracts.ToolCallSucceeded); got != contracts.TestsPassed {
		t.Fatalf("verdict %q, want passed", got)
	}
}

func TestAWrapperFollowedByAPipeGivesNoVerdict(t *testing.T) {
	if got := verdictOfRun(t, "zsh -lc 'go test ./...' | tail", contracts.ToolCallSucceeded); got != "" {
		t.Fatalf("verdict %q, want none", got)
	}
}

func TestAWrapperWithAPipeInsideNeverGivesAVerdict(t *testing.T) {
	if got := verdictOfRun(t, "bash -c 'go test ./... | tail'", contracts.ToolCallSucceeded); got != "" {
		t.Fatalf("verdict %q, want none", got)
	}
}

func TestAWrapperQuotedWithTheOtherQuoteIsReadAsItsScript(t *testing.T) {
	if got := verdictOfRun(t, `bash -c "go test -run 'A'"`, contracts.ToolCallSucceeded); got != contracts.TestsPassed {
		t.Fatalf("verdict %q, want passed", got)
	}
}

func TestAWrapperWhoseScriptHoldsItsOwnQuoteGivesNoVerdict(t *testing.T) {
	if got := verdictOfRun(t, `bash -c 'go test && echo it'\''s'`, contracts.ToolCallSucceeded); got != "" {
		t.Fatalf("verdict %q, want none", got)
	}
}

func TestADoubleQuotedWrapperWithExpansionGivesNoVerdict(t *testing.T) {
	if got := verdictOfRun(t, `bash -c "go test $PKG"`, contracts.ToolCallSucceeded); got != "" {
		t.Fatalf("verdict %q, want none", got)
	}
}

func TestAWrapperWithAPipeAfterTheRunStillCountsAsTheLastRun(t *testing.T) {
	calls := [][]contracts.ToolCall{
		shellCall("1", "go test ./...", contracts.ToolCallSucceeded),
		shellCall("2", "zsh -lc 'go test ./...' | tail", contracts.ToolCallSucceeded),
	}
	if got := verdictOfCalls(calls[0], calls[1]); got != "" {
		t.Fatalf("verdict %q, want none", got)
	}
}

func TestQuotedTextNeitherRunsTestsNorSplitsTheCommand(t *testing.T) {
	for command, want := range map[string]contracts.TestsVerdict{
		`git commit -m "x && go test ./..."`:             "",
		`echo it\'s && go build ./...`:                   "",
		`go test -run 'A|B' ./...`:                       contracts.TestsPassed,
		`go test -run "A\"|B" ./...`:                     contracts.TestsPassed,
		`GOFLAGS="-tags a" go test ./...`:                contracts.TestsPassed,
		`go test ./... 2>&1`:                             contracts.TestsPassed,
		`go test ./... &> out.txt`:                       contracts.TestsPassed,
		`go test -run 'A ./...`:                          "",
		`cd core && bash -c "go test ./...; true"`:       "",
		`bash -lc "go test ./... ; echo \"still fine\""`: "",
		`go test ./... &`:                                "",
		`echo skipped # && go test ./...`:                "",
		`echo $(false && go test ./...)`:                 "",
	} {
		if got := verdictOfRun(t, command, contracts.ToolCallSucceeded); got != want {
			t.Errorf("%q verdict %q, want %q", command, got, want)
		}
	}
}

func TestACommitThatNamesTheTestsKeepsTheirVerdict(t *testing.T) {
	got := verdictOfCalls(
		shellCall("1", "go test ./...", contracts.ToolCallFailed),
		shellCall("2", `git commit -m "fix && go test ./..."`, contracts.ToolCallSucceeded),
	)
	if got != contracts.TestsFailed {
		t.Fatalf("verdict %q, want failed", got)
	}
}

func TestChecksStayOutOfTheTestVerdict(t *testing.T) {
	var runs turnsummary.TestRuns
	runs.Observe(contracts.ToolCall{ID: "t1", State: contracts.ToolCallStarted, Command: "go test ./..."})
	runs.Observe(contracts.ToolCall{ID: "t1", State: contracts.ToolCallFailed})
	runs.Observe(contracts.ToolCall{ID: "l1", State: contracts.ToolCallStarted, Command: "make lint"})
	runs.Observe(contracts.ToolCall{ID: "l1", State: contracts.ToolCallSucceeded})
	if got := runs.Verdict(true); got != contracts.TestsFailed {
		t.Fatalf("verdict %q after failing go test then passing make lint, want failed", got)
	}
}

func TestCheckCommandsAreRecognisedAsChecks(t *testing.T) {
	for _, command := range []string{"scripts/check.sh", "./scripts/check.sh", "make check", "make lint", "cd repo && make lint"} {
		var runs turnsummary.CheckRuns
		runs.Observe(contracts.ToolCall{ID: "c", State: contracts.ToolCallStarted, Command: command})
		runs.Observe(contracts.ToolCall{ID: "c", State: contracts.ToolCallSucceeded})
		check, ok := runs.Current()
		if !ok || check.State != turnsummary.CheckPassed || check.Command == "" || strings.HasPrefix(check.Command, "cd ") {
			t.Errorf("%q: got %+v ok=%v, want the check part passed", command, check, ok)
		}
	}
}

func TestCheckIsRunningUntilItsResultArrives(t *testing.T) {
	var runs turnsummary.CheckRuns
	runs.Observe(contracts.ToolCall{ID: "c", State: contracts.ToolCallStarted, Command: "scripts/check.sh"})
	check, ok := runs.Current()
	if !ok || check.State != turnsummary.CheckRunning || check.Command != "scripts/check.sh" {
		t.Fatalf("got %+v ok=%v, want running scripts/check.sh", check, ok)
	}
	runs.Observe(contracts.ToolCall{ID: "c", State: contracts.ToolCallFailed})
	if check, _ := runs.Current(); check.State != turnsummary.CheckFailed {
		t.Fatalf("state %q after a failed result, want failed", check.State)
	}
}

func TestUnclearCheckCommandsAreNotReported(t *testing.T) {
	for _, command := range []string{"make check 'unclosed", "make check | tee log", "make check; make lint"} {
		var runs turnsummary.CheckRuns
		runs.Observe(contracts.ToolCall{ID: "c", State: contracts.ToolCallStarted, Command: command})
		if check, ok := runs.Current(); ok {
			t.Errorf("%q: got %+v, want no check", command, check)
		}
	}
}

func TestATruncatedCommandClearsTheCheck(t *testing.T) {
	var runs turnsummary.CheckRuns
	runs.Observe(contracts.ToolCall{ID: "c", State: contracts.ToolCallStarted, Command: "make check"})
	runs.Observe(contracts.ToolCall{ID: "d", State: contracts.ToolCallStarted, Command: strings.Repeat("x", timeline.MaxCommandBytes)})
	if _, ok := runs.Current(); ok {
		t.Fatal("a truncated command must not leave a check reported")
	}
}
