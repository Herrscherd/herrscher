package host

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const lockedRuleLine = "deny Bash(rm -rf*)"

func lockConfiguredRules(t *testing.T, rules ...string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", dir)
	body, err := json.Marshal(map[string]any{"approvals": map[string]any{"locked": rules}})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), body, 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
}

func TestApproveRulesJSONExposesOriginAndDate(t *testing.T) {
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	approvalTab := newApprovalTableWithNoMountedLeaf(io.Discard)
	sessionTab := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	reg, st := approveReg(t, approvalTab, sessionTab)
	if err := st.AddApprovalRuleFrom("allow Bash(ls*)", state.OriginAgreement); err != nil {
		t.Fatalf("AddApprovalRuleFrom: %v", err)
	}
	if _, err := reg.Dispatch(context.Background(), []string{"approve", "rule", "ask Bash(git push*)"}); err != nil {
		t.Fatalf("approve rule: %v", err)
	}
	out, err := cli.Plain(reg.Dispatch(context.Background(), []string{"approve", "rules", "--json"}))
	if err != nil {
		t.Fatalf("approve rules --json: %v", err)
	}
	var views []ruleView
	if err := json.Unmarshal([]byte(out), &views); err != nil {
		t.Fatalf("decode %q: %v", out, err)
	}
	if len(views) != 2 {
		t.Fatalf("views = %+v, want two rules", views)
	}
	if views[0].Rule != "allow Bash(ls*)" || views[0].Origin != state.OriginAgreement || views[0].Date == "" {
		t.Fatalf("agreement rule = %+v, want origin agreement with a date", views[0])
	}
	if views[1].Origin != state.OriginManual || views[1].Date == "" {
		t.Fatalf("manual rule = %+v, want origin manual with a date", views[1])
	}
}

func TestLockedRuleCannotBeRemoved(t *testing.T) {
	lockConfiguredRules(t, lockedRuleLine)
	approvalTab := newApprovalTableWithNoMountedLeaf(io.Discard)
	sessionTab := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	reg, st := approveReg(t, approvalTab, sessionTab)
	if err := st.AddApprovalRuleFrom(lockedRuleLine, state.OriginManual); err != nil {
		t.Fatalf("AddApprovalRuleFrom: %v", err)
	}
	_, err := reg.Dispatch(context.Background(), []string{"approve", "rule", "--rm", lockedRuleLine})
	var refused lockedRuleError
	if !errors.As(err, &refused) || refused.Rule != lockedRuleLine {
		t.Fatalf("err = %v, want a locked rule refusal for %q", err, lockedRuleLine)
	}
	if len(st.ApprovalRules()) != 1 {
		t.Fatal("a refused removal must leave the rule in place")
	}
}

func TestLockedRuleListedAsLockedAndEnforced(t *testing.T) {
	lockConfiguredRules(t, lockedRuleLine)
	approvalTab := newApprovalTableWithNoMountedLeaf(io.Discard)
	sessionTab := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	reg, _ := approveReg(t, approvalTab, sessionTab)
	out, err := cli.Plain(reg.Dispatch(context.Background(), []string{"approve", "rules", "--json"}))
	if err != nil {
		t.Fatalf("approve rules --json: %v", err)
	}
	if want := `"origin":"locked"`; !strings.Contains(out, want) {
		t.Fatalf("listing %q must show the rule as locked", out)
	}
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	pol, _ := sessionPolicy(newHostMessages(), testLanguage(), io.Discard, st, nil, "never-created")
	if len(pol) != 1 || pol[0].String() != lockedRuleLine {
		t.Fatalf("policy = %v, want the locked rule enforced", pol)
	}
}
