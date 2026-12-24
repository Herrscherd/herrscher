package host

import (
	"io"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestSubagentSwitchRefusesTaskAndAgent(t *testing.T) {
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	if err := st.SetExecutionDefaults(approval.ExecutionDefaults{Subagents: false, Subscriptions: true}); err != nil {
		t.Fatalf("SetExecutionDefaults: %v", err)
	}
	pol, _ := sessionPolicy(clitext.NewMessages(), testLanguage(), io.Discard, st, nil, "never-created")
	for _, tool := range []string{"Task", "Agent"} {
		decision, matched := pol.Decide(approval.Request{Tool: tool})
		if !matched || decision != approval.Deny {
			t.Fatalf("%s with sub-agents off: decision = %v matched = %v, want a deny", tool, decision, matched)
		}
	}
}
