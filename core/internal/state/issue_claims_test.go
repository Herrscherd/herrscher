package state

import (
	"path/filepath"
	"testing"
)

func TestIssueClaimOfReturnsTheMostRecentClaimOfTheSession(t *testing.T) {
	store := NewState(filepath.Join(t.TempDir(), "state.json"))
	const repo = "forge.example.test/a/b"
	for _, number := range []int{9, 10} {
		if _, err := store.ClaimIssue(repo, number, "alpha"); err != nil {
			t.Fatal(err)
		}
	}
	claim, ok := store.IssueClaimOf("alpha")
	if !ok || claim.Number != 10 {
		t.Fatalf("IssueClaimOf(alpha) = %+v, %v; want #10, the most recent", claim, ok)
	}
	if claims := store.IssueClaims(); len(claims) != 2 {
		t.Fatalf("claims = %+v, want both kept so the poller does not take them again", claims)
	}
}

func TestSetIssueTasksMarksTheClaimReadAndAFreshClaimUnread(t *testing.T) {
	store := NewState(filepath.Join(t.TempDir(), "state.json"))
	const repo = "forge.example.test/a/b"
	if _, err := store.ClaimIssue(repo, 9, "alpha"); err != nil {
		t.Fatal(err)
	}
	if claim, _ := store.IssueClaimOf("alpha"); claim.Read {
		t.Fatalf("fresh claim = %+v, want unread", claim)
	}
	if err := store.SetIssueTasks(repo, 9, 0, 0); err != nil {
		t.Fatal(err)
	}
	if claim, _ := store.IssueClaimOf("alpha"); !claim.Read {
		t.Fatalf("claim after an empty body = %+v, want read", claim)
	}
}
