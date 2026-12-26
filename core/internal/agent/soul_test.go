package agent

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func soulStoreWith(t *testing.T, name, soul string) *Store {
	t.Helper()
	s := NewStore(t.TempDir())
	if _, err := s.Create(CreateSpec{Name: name, Soul: soul}); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSoulHistoryListsTheNewestVersionFirst(t *testing.T) {
	s := soulStoreWith(t, "alice", "first")
	if err := s.SetSoul("alice", "second"); err != nil {
		t.Fatal(err)
	}
	history, err := s.SoulHistory("alice")
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 2 || history[0].Soul != "second" || history[1].Soul != "first" {
		t.Fatalf("history = %+v, want second then first", history)
	}
}

func TestSoulHistoryIdenticalRewriteAddsNothing(t *testing.T) {
	s := soulStoreWith(t, "alice", "same")
	if err := s.SetSoul("alice", "same"); err != nil {
		t.Fatal(err)
	}
	history, err := s.SoulHistory("alice")
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 1 {
		t.Fatalf("history has %d versions, want 1", len(history))
	}
}

func TestSoulHistoryKeepsFiftyVersionsDroppingTheOldest(t *testing.T) {
	s := soulStoreWith(t, "alice", "v0")
	for index := 1; index <= 60; index++ {
		if err := s.SetSoul("alice", fmt.Sprintf("v%d", index)); err != nil {
			t.Fatal(err)
		}
	}
	history, err := s.SoulHistory("alice")
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != MaxSoulVersions {
		t.Fatalf("history has %d versions, want %d", len(history), MaxSoulVersions)
	}
	if history[0].Soul != "v60" || history[len(history)-1].Soul != "v11" {
		t.Fatalf("history spans %q..%q, want v60..v11", history[0].Soul, history[len(history)-1].Soul)
	}
}

func TestSoulRetryAfterAStopWritesNoDuplicate(t *testing.T) {
	s := soulStoreWith(t, "alice", "before")
	if err := s.SetSoul("alice", "after"); err != nil {
		t.Fatal(err)
	}
	soulPath := filepath.Join(s.Root(), "alice", "SOUL.md")
	if err := os.WriteFile(soulPath, []byte("before"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSoul("alice", "after"); err != nil {
		t.Fatal(err)
	}
	history, err := s.SoulHistory("alice")
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 2 {
		t.Fatalf("history has %d versions after a retry, want 2", len(history))
	}
	got, err := os.ReadFile(soulPath)
	if err != nil || string(got) != "after" {
		t.Fatalf("SOUL.md = %q err %v, want after", got, err)
	}
}

func TestSoulHistoryOfAnUnknownAgentErrors(t *testing.T) {
	s := NewStore(t.TempDir())
	if _, err := s.SoulHistory("ghost"); err == nil {
		t.Fatal("want an error for a missing agent")
	}
}

func TestCreateRecordsWhenTheAgentWasMade(t *testing.T) {
	s := NewStore(t.TempDir())
	created, err := s.Create(CreateSpec{Name: "alice", Soul: "s"})
	if err != nil {
		t.Fatal(err)
	}
	at, err := time.Parse(time.RFC3339, created.CreatedAt)
	if err != nil {
		t.Fatalf("CreatedAt %q is not RFC 3339: %v", created.CreatedAt, err)
	}
	if time.Since(at) > time.Minute {
		t.Fatalf("CreatedAt %v is not recent", at)
	}
	read, found := s.Get("alice")
	if !found || read.CreatedAt != created.CreatedAt {
		t.Fatalf("Get CreatedAt = %q, want %q", read.CreatedAt, created.CreatedAt)
	}
}

func TestAgentCannotBeNamedAsTheSharedFile(t *testing.T) {
	s := NewStore(t.TempDir())
	if _, err := s.Create(CreateSpec{Name: userFile, Soul: "s"}); err == nil {
		t.Fatal("an agent named USER.md must be refused")
	}
}

func TestSharedSoulRefusesAnyOtherName(t *testing.T) {
	s := NewStore(t.TempDir())
	err := s.SetSharedSoul("OTHER.md", "text")
	if _, ok := errors.AsType[*SharedSoulNameError](err); !ok {
		t.Fatalf("error = %v, want a SharedSoulNameError", err)
	}
}

func TestSharedSoulIsWrittenAtTheAgentsRoot(t *testing.T) {
	s := soulStoreWith(t, "alice", "s")
	if err := s.SetSharedSoul(userFile, "prefers Go"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(s.Root(), userFile))
	if err != nil || string(got) != "prefers Go" {
		t.Fatalf("got %q err %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(s.Root(), "alice", userFile)); !os.IsNotExist(err) {
		t.Fatal("no per-agent USER.md may be written")
	}
}

func TestSharedSoulCountsTheAgents(t *testing.T) {
	s := soulStoreWith(t, "alice", "s")
	if _, err := s.Create(CreateSpec{Name: "bob", Soul: "s"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSharedSoul(userFile, "shared"); err != nil {
		t.Fatal(err)
	}
	shared, found, err := s.SharedSoul()
	if err != nil || !found {
		t.Fatalf("found %v err %v", found, err)
	}
	if shared.Name != userFile || shared.Agents != 2 || shared.Soul != "shared" {
		t.Fatalf("shared = %+v", shared)
	}
}

func TestSharedSoulEmptyTextRemovesIt(t *testing.T) {
	s := soulStoreWith(t, "alice", "s")
	if err := s.SetSharedSoul(userFile, "shared"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSharedSoul(userFile, ""); err != nil {
		t.Fatal(err)
	}
	if _, found, err := s.SharedSoul(); err != nil || found {
		t.Fatalf("found %v err %v after an empty text, want none", found, err)
	}
}

func TestSharedSoulOverBudgetIsRefused(t *testing.T) {
	s := NewStore(t.TempDir())
	s.SetUserBudget(50)
	err := s.SetSharedSoul(userFile, strings.Repeat("é", 100))
	var budget *contracts.BudgetError
	if !errors.As(err, &budget) {
		t.Fatalf("want *contracts.BudgetError, got %T (%v)", err, err)
	}
	if _, statErr := os.Stat(filepath.Join(s.Root(), userFile)); !os.IsNotExist(statErr) {
		t.Fatal("the shared file must not be written when over budget")
	}
}

func TestConcurrentSoulsAllReachTheHistory(t *testing.T) {
	s := soulStoreWith(t, "alice", "v0")
	const writers = 12
	var writing sync.WaitGroup
	for index := range writers {
		writing.Go(func() {
			if err := s.SetSoul("alice", fmt.Sprintf("v%d", index+1)); err != nil {
				t.Error(err)
			}
		})
	}
	writing.Wait()
	history, err := s.SoulHistory("alice")
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != writers+1 {
		t.Fatalf("history has %d versions, want %d", len(history), writers+1)
	}
	if current, err := s.Soul("alice"); err != nil || current != history[0].Soul {
		t.Fatalf("soul = %q, %v, want the newest version %q", current, err, history[0].Soul)
	}
}
