package host

import (
	"context"
	"io"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func newStoredWaitDesk(t *testing.T, wait time.Duration) *approvalDesk {
	t.Helper()
	approvalTab := newApprovalTableWithNoMountedLeaf(io.Discard)
	sessionTab := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
	_, st := approveReg(t, approvalTab, sessionTab)
	if err := st.AddApprovalRule("ask Bash(git push*)"); err != nil {
		t.Fatalf("AddApprovalRule: %v", err)
	}
	if err := st.SetExecutionDefaults(state.ExecutionDefaults{ApprovalWait: wait, Subagents: true, Subscriptions: true}); err != nil {
		t.Fatalf("SetExecutionDefaults: %v", err)
	}
	sessionTab.register("s1", &sessionDriver{messages: clitext.NewMessages(), cliMessages: clitext.NewMessages(), persists: newPersistWrites(), name: "s1"})
	return newApprovalDesk(clitext.NewMessages(), fixedLanguage(i18n.English), io.Discard, st, nil, approvalTab, sessionTab)
}

func TestTheStoredWaitIsTheWaitTheBridgeGateApplies(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk := newStoredWaitDesk(t, 30*time.Second)
		started := time.Now()
		answers := askBridgeInBackground(desk)
		if answer := <-answers; answer.Allowed() {
			t.Fatalf("an unanswered question must be refused, got %+v", answer)
		}
		if elapsed := time.Since(started); elapsed != 30*time.Second {
			t.Fatalf("the question was refused after %v, want the stored 30s", elapsed)
		}
	})
}

func TestTheStoredWaitIsTheWaitTheHookGateApplies(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk := newStoredWaitDesk(t, 30*time.Second)
		started := time.Now()
		decisions := make(chan approval.Decision, 1)
		go func() {
			decision, _ := desk.decideVerb(context.Background(), "s1", approval.Request{Tool: "Bash", Subject: "git push"})
			decisions <- decision
		}()
		if decision := <-decisions; decision == approval.Allow {
			t.Fatal("an unanswered hook question must be refused")
		}
		if elapsed := time.Since(started); elapsed != 30*time.Second {
			t.Fatalf("the hook question was refused after %v, want the stored 30s", elapsed)
		}
	})
}
