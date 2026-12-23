package host

import (
	"strings"
	"testing"
)

func TestValidateTerminalRunsAcceptsEveryDeclaredCommand(t *testing.T) {
	if err := ValidateTerminalRuns(RefusedTerminals()); err != nil {
		t.Fatal(err)
	}
}

func TestValidateTerminalRunsReportsCommandWithoutRun(t *testing.T) {
	runs := RefusedTerminals()
	delete(runs, TerminalKey(nsProxy, verbEvents))
	err := ValidateTerminalRuns(runs)
	if err == nil || !strings.Contains(err.Error(), "terminal command without run: proxy events") {
		t.Fatalf("error %v, want the proxy events command reported without run", err)
	}
}

func TestValidateTerminalRunsReportsRunWithoutCommand(t *testing.T) {
	runs := RefusedTerminals()
	runs[TerminalKey("account", "purge")] = RefuseTerminal([]string{"account", "purge"})
	err := ValidateTerminalRuns(runs)
	if err == nil || !strings.Contains(err.Error(), "run without terminal command: account purge") {
		t.Fatalf("error %v, want the account purge run reported without command", err)
	}
}

func TestValidateTerminalRunsReportsNilRun(t *testing.T) {
	runs := RefusedTerminals()
	runs[TerminalKey(nsAccount, verbList)] = nil
	if err := ValidateTerminalRuns(runs); err == nil {
		t.Fatal("nil run accepted")
	}
}
