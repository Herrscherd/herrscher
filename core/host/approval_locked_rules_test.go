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

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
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
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	reg, st := approveReg(t, approvalTab, sessionTab)
	if err := st.AddApprovalRule("allow Bash(ls*)", approval.OriginAgreement); err != nil {
		t.Fatalf("AddApprovalRule: %v", err)
	}
	if _, err := reg.Dispatch(context.Background(), []string{"approve", "rule", "ask Bash(git push*)"}); err != nil {
		t.Fatalf("approve rule: %v", err)
	}
	out, err := dispatchText(context.Background(), reg, []string{"approve", "rules", "--json"})
	if err != nil {
		t.Fatalf("approve rules --json: %v", err)
	}
	var views []struct {
		Rule   string          `json:"rule"`
		Origin approval.Origin `json:"origin"`
		Date   string          `json:"date"`
	}
	if err := json.Unmarshal([]byte(out), &views); err != nil {
		t.Fatalf("decode %q: %v", out, err)
	}
	if len(views) != 2 {
		t.Fatalf("views = %+v, want two rules", views)
	}
	if views[0].Rule != "allow Bash(ls*)" || views[0].Origin != approval.OriginAgreement || views[0].Date == "" {
		t.Fatalf("agreement rule = %+v, want origin agreement with a date", views[0])
	}
	if views[1].Origin != approval.OriginManual || views[1].Date == "" {
		t.Fatalf("manual rule = %+v, want origin manual with a date", views[1])
	}
}

func TestLockedRuleCannotBeRemoved(t *testing.T) {
	lockConfiguredRules(t, lockedRuleLine)
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	reg, st := approveReg(t, approvalTab, sessionTab)
	if err := st.AddApprovalRule(lockedRuleLine, approval.OriginManual); err != nil {
		t.Fatalf("AddApprovalRule: %v", err)
	}
	_, err := reg.Dispatch(context.Background(), []string{"approve", "rule", "--rm", lockedRuleLine})
	var refused *approval.LockedRuleError
	if !errors.As(err, &refused) || refused.Rule != lockedRuleLine {
		t.Fatalf("err = %v, want a locked rule refusal for %q", err, lockedRuleLine)
	}
	if len(st.ApprovalRules()) != 1 {
		t.Fatal("a refused removal must leave the rule in place")
	}
}

func TestLockedRuleListedAsLockedAndEnforced(t *testing.T) {
	lockConfiguredRules(t, lockedRuleLine)
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	reg, _ := approveReg(t, approvalTab, sessionTab)
	out, err := dispatchText(context.Background(), reg, []string{"approve", "rules", "--json"})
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
	pol := posturesOf(clitext.NewMessages(), testLanguage(), io.Discard, st, nil).Of("never-created").Policy
	if len(pol) != 1 || pol[0].String() != lockedRuleLine {
		t.Fatalf("policy = %v, want the locked rule enforced", pol)
	}
}
