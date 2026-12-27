package postureview

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type desk struct {
	Reader

	store    *state.State
	agents   string
	troubles []Trouble
}

func seatedDesk(t *testing.T, locked ...string) *desk {
	t.Helper()
	seated := &desk{store: state.NewState(filepath.Join(t.TempDir(), "state.json")), agents: t.TempDir()}
	seated.Reader = New(Needs{
		Store:  seated.store,
		Rules:  approval.NewRuleBook(seated.store, func() []string { return locked }),
		Agents: agent.NewStore(seated.agents),
		Report: func(trouble Trouble) { seated.troubles = append(seated.troubles, trouble) },
	})
	return seated
}

func (d *desk) open(t *testing.T, session state.Session) {
	t.Helper()
	session.Person = authz.LocalPersonID
	if err := d.store.AddSessionInSlot(session, nil); err != nil {
		t.Fatal(err)
	}
}

func (d *desk) rule(t *testing.T, rules ...string) {
	t.Helper()
	for _, rule := range rules {
		if err := d.store.AddApprovalRule(rule, approval.OriginManual); err != nil {
			t.Fatal(err)
		}
	}
}

func (d *desk) write(t *testing.T, name, rules string) string {
	t.Helper()
	home := filepath.Join(d.agents, name)
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, approvalsFile)
	if err := os.WriteFile(path, []byte(rules), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func decides(t *testing.T, policy approval.Policy, tool, subject string, want approval.Decision) {
	t.Helper()
	got, matched := policy.Decide(approval.Request{Tool: tool, Subject: subject})
	if !matched || got != want {
		t.Errorf("%s %s: decision = %v, matched %v, want %v", tool, subject, got, matched, want)
	}
}

func TestTheFileOfTheAgentTightensTheRulesOfTheDaemon(t *testing.T) {
	seated := seatedDesk(t)
	seated.write(t, "a1", "deny Bash(git push*)\n")
	seated.rule(t, "nonsense", "ask Bash(git push*)", "ask Write")
	seated.open(t, state.Session{Name: "s1", ChannelID: "c1", Agent: "a1", Approvals: "strict"})
	posture := seated.Of("s1")
	if posture.Mode != approval.ModeStrict || posture.Person != authz.LocalPersonID {
		t.Errorf("posture = %+v, want the session's own mode and person", posture)
	}
	decides(t, posture.Policy, "Bash", "git push", approval.Deny)
	decides(t, posture.Policy, "Write", "", approval.Ask)
}

func TestAnUnknownSessionAnswersToTheRulesOfTheDaemon(t *testing.T) {
	seated := seatedDesk(t)
	seated.rule(t, "deny Bash(rm -rf*)")
	posture := seated.Of("never-created")
	if posture.Mode != 0 {
		t.Errorf("mode = %v, want the unset mode of a session that is not there", posture.Mode)
	}
	decides(t, posture.Policy, "Bash", "rm -rf /", approval.Deny)
}

func TestAnAgentWithoutAFileAddsNoRuleAndNoTrouble(t *testing.T) {
	seated := seatedDesk(t)
	if err := os.MkdirAll(filepath.Join(seated.agents, "a1"), 0o755); err != nil {
		t.Fatal(err)
	}
	seated.open(t, state.Session{Name: "s1", ChannelID: "c1", Agent: "a1"})
	if posture := seated.Of("s1"); len(posture.Policy) != 0 || len(seated.troubles) != 0 {
		t.Errorf("policy = %v, troubles = %+v, want none", posture.Policy, seated.troubles)
	}
}

func TestWithoutSubagentsTheirToolsAreDenied(t *testing.T) {
	seated := seatedDesk(t)
	if err := seated.store.SetExecutionDefaults(approval.ExecutionDefaults{Subscriptions: true}); err != nil {
		t.Fatal(err)
	}
	policy := seated.Of("never-created").Policy
	decides(t, policy, "Task", "", approval.Deny)
	decides(t, policy, "Agent", "", approval.Deny)
}

func TestTheToolRulesOfAServerReachASessionWithoutAgent(t *testing.T) {
	seated := seatedDesk(t)
	rules := map[string]mcp.ToolRule{"write_file": mcp.ToolNever, "search": mcp.ToolAsk, "read_file": mcp.ToolAuto}
	if err := seated.store.AddMCPServers([]mcp.Record{{Name: "docs", Transport: "stdio", Command: "docs-mcp", ToolRules: rules}}); err != nil {
		t.Fatal(err)
	}
	seated.open(t, state.Session{Name: "plain", ChannelID: "c1", Approvals: "strict"})
	policy := seated.Of("plain").Policy
	decides(t, policy, "mcp__docs__write_file", "", approval.Deny)
	decides(t, policy, "mcp__docs__search", "", approval.Ask)
	decides(t, policy, "mcp__docs__read_file", "", approval.Allow)
	if _, matched := policy.Decide(approval.Request{Tool: "mcp__docs__other"}); matched {
		t.Error("a tool without a rule matches one")
	}
}

func TestWhatCannotBeReadIsReportedAndLeftOut(t *testing.T) {
	seated := seatedDesk(t, "locked nonsense")
	path := seated.write(t, "a1", "file nonsense\n")
	seated.rule(t, "stored nonsense")
	seated.open(t, state.Session{Name: "s1", ChannelID: "c1", Agent: "a1"})
	if posture := seated.Of("s1"); len(posture.Policy) != 0 {
		t.Errorf("policy = %v, want nothing readable", posture.Policy)
	}
	want := []Trouble{
		{Kind: TroubleLockedRule, Rule: "locked nonsense"},
		{Kind: TroubleStoredRule, Rule: "stored nonsense"},
		{Kind: TroubleAgentRule, Path: path},
	}
	if len(seated.troubles) != len(want) {
		t.Fatalf("troubles = %+v, want %d", seated.troubles, len(want))
	}
	for _, trouble := range seated.troubles {
		told := Trouble{Kind: trouble.Kind, Rule: trouble.Rule, Path: trouble.Path}
		if !slices.Contains(want, told) || trouble.Cause == nil {
			t.Errorf("trouble = %+v, want one of %+v and its cause", trouble, want)
		}
	}
}

func TestAFileThatCannotBeOpenedIsReported(t *testing.T) {
	seated := seatedDesk(t)
	path := filepath.Join(seated.agents, "a1", approvalsFile)
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	seated.open(t, state.Session{Name: "s1", ChannelID: "c1", Agent: "a1"})
	seated.Of("s1")
	if len(seated.troubles) != 1 || seated.troubles[0].Kind != TroubleAgentFile || seated.troubles[0].Path != path {
		t.Errorf("troubles = %+v, want the file %s", seated.troubles, path)
	}
}
