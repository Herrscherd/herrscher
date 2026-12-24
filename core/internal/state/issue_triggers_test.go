package state

import (
	"fmt"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/issuetrigger"
)

func TestAdvanceIssueWatchOnlyMovesFromTheExpectedWatch(t *testing.T) {
	store := NewState(filepath.Join(t.TempDir(), "state.json"))
	start := time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)
	first := issuetrigger.Watch{Since: start}
	moved, err := store.AdvanceIssueWatch("forge.example.test/a/b", "label:ready", issuetrigger.Watch{}, first)
	if err != nil || !moved {
		t.Fatalf("first advance = %v, %v; want it to apply", moved, err)
	}
	stale, err := store.AdvanceIssueWatch("forge.example.test/a/b", "label:ready", issuetrigger.Watch{}, issuetrigger.Watch{Since: start.Add(time.Hour)})
	if err != nil || stale {
		t.Fatalf("advance from a stale watch = %v, %v; want refused", stale, err)
	}
	if got := store.IssueTriggerRepo("forge.example.test/a/b").Watches["label:ready"]; !got.Since.Equal(start) {
		t.Fatalf("watch = %+v, want the first one kept", got)
	}
}

func TestClaimIssueTakesEachNumberOnceAndBoundsTheList(t *testing.T) {
	store := NewState(filepath.Join(t.TempDir(), "state.json"))
	claimed, err := store.ClaimIssue("forge.example.test/a/b", 1, "issue-a-b-1")
	if err != nil || !claimed {
		t.Fatalf("first claim = %v, %v", claimed, err)
	}
	again, err := store.ClaimIssue("forge.example.test/a/b", 1, "issue-a-b-1")
	if err != nil || again {
		t.Fatalf("second claim = %v, %v; want refused", again, err)
	}
	for number := 2; number <= maxTakenIssues+10; number++ {
		if _, err := store.ClaimIssue("forge.example.test/a/b", number, fmt.Sprintf("issue-a-b-%d", number)); err != nil {
			t.Fatal(err)
		}
	}
	record := store.IssueTriggerRepo("forge.example.test/a/b")
	if len(record.Taken) != maxTakenIssues || record.Taken[len(record.Taken)-1].Number != maxTakenIssues+10 {
		t.Fatalf("taken = %d entries, want the newest %d", len(record.Taken), maxTakenIssues)
	}
}

func TestReleaseIssueLetsTheNextReadTakeItAgain(t *testing.T) {
	store := NewState(filepath.Join(t.TempDir(), "state.json"))
	if _, err := store.ClaimIssue("forge.example.test/a/b", 5, "issue-a-b-5"); err != nil {
		t.Fatal(err)
	}
	if err := store.ReleaseIssue("forge.example.test/a/b", 5); err != nil {
		t.Fatal(err)
	}
	claimed, err := store.ClaimIssue("forge.example.test/a/b", 5, "issue-a-b-5")
	if err != nil || !claimed {
		t.Fatalf("claim after release = %v, %v", claimed, err)
	}
}

func TestConcurrentClaimsOfOneIssueHaveOneWinner(t *testing.T) {
	store := NewState(filepath.Join(t.TempDir(), "state.json"))
	const contenders = 20
	var (
		wins atomic.Int32
		wg   sync.WaitGroup
	)
	for range contenders {
		wg.Go(func() {
			claimed, err := store.ClaimIssue("Herrscherd/herrscher", 7, "issue-session-7")
			if err != nil {
				t.Error(err)
				return
			}
			if claimed {
				wins.Add(1)
			}
		})
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatalf("winners = %d, want exactly 1", wins.Load())
	}
}

func TestIssueClaimsListsEveryTakenIssue(t *testing.T) {
	store := NewState(filepath.Join(t.TempDir(), "state.json"))
	if _, err := store.ClaimIssue("Herrscherd/herrscher", 3, "issue-a-3"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ClaimIssue("Herrscherd/other", 4, "issue-b-4"); err != nil {
		t.Fatal(err)
	}
	claims := store.IssueClaims()
	want := []forge.IssueClaim{
		{Repo: "Herrscherd/herrscher", Number: 3, Session: "issue-a-3"},
		{Repo: "Herrscherd/other", Number: 4, Session: "issue-b-4"},
	}
	if !slices.Equal(claims, want) {
		t.Fatalf("claims = %+v, want %+v", claims, want)
	}
}

func TestRetakeIssueClearsTheIdentityOfTheLostSession(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	store := NewState(path)
	const repo = "forge.example.test/a/b"
	if _, err := store.ClaimIssue(repo, 7, "issue-a-b-7"); err != nil {
		t.Fatal(err)
	}
	if err := store.BindIssueSession(repo, 7, "incarnation-1"); err != nil {
		t.Fatal(err)
	}
	retaken, err := store.RetakeIssue(repo, 7, "issue-a-b-7-again")
	if err != nil || !retaken {
		t.Fatalf("RetakeIssue = %v, %v; want the issue retaken", retaken, err)
	}
	restored, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	entry := restored.IssueTriggerRepo(repo).Taken[0]
	if entry.Session != "issue-a-b-7-again" || entry.Incarnation != "" {
		t.Fatalf("persisted entry = session %q incarnation %q, want the new session and no identity", entry.Session, entry.Incarnation)
	}
}

func TestBindIssueSessionPersistsTheIdentityWithoutAnyLaterWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	store := NewState(path)
	const repo = "forge.example.test/a/b"
	if _, err := store.ClaimIssue(repo, 9, "issue-a-b-9"); err != nil {
		t.Fatal(err)
	}
	if err := store.BindIssueSession(repo, 9, "incarnation-x"); err != nil {
		t.Fatal(err)
	}
	restored, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := restored.IssueTriggerRepo(repo).Taken[0].Incarnation; got != "incarnation-x" {
		t.Fatalf("persisted incarnation = %q, want incarnation-x", got)
	}
}
