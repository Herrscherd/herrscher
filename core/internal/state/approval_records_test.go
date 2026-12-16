package state

import (
	"path/filepath"
	"testing"
)

func TestApprovalRuleEntriesCarryOriginAndDate(t *testing.T) {
	st := newTestState(t)
	if err := st.AddApprovalRuleFrom("allow Bash(ls*)", OriginAgreement); err != nil {
		t.Fatalf("AddApprovalRuleFrom: %v", err)
	}
	entries := st.ApprovalRuleEntries()
	if len(entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(entries))
	}
	if entries[0].Origin != OriginAgreement {
		t.Fatalf("origin = %q, want %q", entries[0].Origin, OriginAgreement)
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
	if err := st.AddApprovalRuleFrom("ask Bash(git push*)", OriginManual); err != nil {
		t.Fatalf("AddApprovalRuleFrom: %v", err)
	}
	reloaded, reloadErr := LoadState(path)
	if reloadErr != nil {
		t.Fatalf("reload: %v", reloadErr)
	}
	entries := reloaded.ApprovalRuleEntries()
	if len(entries) != 1 || entries[0].Origin != OriginManual || entries[0].Added.IsZero() {
		t.Fatalf("reloaded entries = %+v, want one manual rule with a date", entries)
	}
}

func TestLegacyApprovalRuleReadsAsManualWithoutDate(t *testing.T) {
	st := newTestState(t)
	st.Approvals = []string{"ask Bash(git push*)"}
	entries := st.ApprovalRuleEntries()
	if entries[0].Origin != OriginManual || !entries[0].Added.IsZero() {
		t.Fatalf("legacy entry = %+v, want manual without date", entries[0])
	}
}

func TestRemoveApprovalRuleDropsItsRecord(t *testing.T) {
	st := newTestState(t)
	if err := st.AddApprovalRuleFrom("ask Bash(git push*)", OriginAgreement); err != nil {
		t.Fatalf("AddApprovalRuleFrom: %v", err)
	}
	if removed, err := st.RemoveApprovalRule("ask Bash(git push*)"); err != nil || !removed {
		t.Fatalf("RemoveApprovalRule = %v, %v", removed, err)
	}
	if len(st.ApprovalRecords) != 0 {
		t.Fatalf("records = %+v, want none after removal", st.ApprovalRecords)
	}
}
