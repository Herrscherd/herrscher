package state

import (
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/approval"
)

func TestApprovalRulesCarryOriginAndDate(t *testing.T) {
	st := newTestState(t)
	if err := st.AddApprovalRule("allow Bash(ls*)", approval.OriginAgreement); err != nil {
		t.Fatalf("AddApprovalRule: %v", err)
	}
	entries := st.ApprovalRules()
	if len(entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(entries))
	}
	if entries[0].Origin != approval.OriginAgreement {
		t.Fatalf("origin = %q, want %q", entries[0].Origin, approval.OriginAgreement)
	}
	if entries[0].Added.IsZero() {
		t.Fatal("a rule added now must carry its date")
	}
}

func TestApprovalRuleOriginSurvivesReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st, err := LoadState(path)
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	if err := st.AddApprovalRule("ask Bash(git push*)", approval.OriginManual); err != nil {
		t.Fatalf("AddApprovalRule: %v", err)
	}
	reloaded, reloadErr := LoadState(path)
	if reloadErr != nil {
		t.Fatalf("reload: %v", reloadErr)
	}
	entries := reloaded.ApprovalRules()
	if len(entries) != 1 || entries[0].Origin != approval.OriginManual || entries[0].Added.IsZero() {
		t.Fatalf("reloaded entries = %+v, want one manual rule with a date", entries)
	}
}

func TestLegacyApprovalRuleReadsAsManualWithoutDate(t *testing.T) {
	st := newTestState(t)
	st.Approvals = []string{"ask Bash(git push*)"}
	entries := st.ApprovalRules()
	if entries[0].Origin != approval.OriginManual || !entries[0].Added.IsZero() {
		t.Fatalf("legacy entry = %+v, want manual without date", entries[0])
	}
}

func TestRemoveApprovalRuleDropsItsRecord(t *testing.T) {
	st := newTestState(t)
	if err := st.AddApprovalRule("ask Bash(git push*)", approval.OriginAgreement); err != nil {
		t.Fatalf("AddApprovalRule: %v", err)
	}
	if removed, err := st.RemoveApprovalRule("ask Bash(git push*)"); err != nil || !removed {
		t.Fatalf("RemoveApprovalRule = %v, %v", removed, err)
	}
	if len(st.ApprovalRecords) != 0 {
		t.Fatalf("records = %+v, want none after removal", st.ApprovalRecords)
	}
}
