package state

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/forge"
)

func TestAPullRequestNumberWithoutItsStateIsUnknown(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	must(t, os.WriteFile(path, []byte(`{"sessions":[{"name":"main","pullRequest":42}]}`), 0o600))

	s, err := LoadState(path)
	must(t, err)
	got, ok := s.FindSession("main")
	if !ok {
		t.Fatal("session main did not load")
	}
	record := got.PullRequestRecord()
	if record.Number != 42 {
		t.Fatalf("pull request number = %d, want 42", record.Number)
	}
	if record.Known() {
		t.Fatalf("record %+v reports a known state, want unknown", record)
	}
}

func TestRefreshPullRequestReplacesStateDraftAndURL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	must(t, s.AddSessionInSlot(Session{Name: "main"}, nil))
	must(t, s.RecordPullRequest("main", forge.PullRequestRecord{Number: 7, State: contracts.PullRequestOpen, Draft: true, URL: "https://example.test/pull/7"}))

	refreshed := forge.PullRequestRecord{Number: 7, State: contracts.PullRequestMerged, Draft: false, URL: "https://example.test/pull/7/merged"}
	must(t, s.RefreshPullRequest("main", refreshed))

	reloaded, err := LoadState(path)
	must(t, err)
	got, _ := reloaded.FindSession("main")
	if got := got.PullRequestRecord(); got != refreshed {
		t.Fatalf("reloaded record = %+v, want %+v", got, refreshed)
	}
}

func TestRefreshPullRequestRefusesAnotherNumber(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	must(t, s.AddSessionInSlot(Session{Name: "main"}, nil))
	must(t, s.RecordPullRequest("main", forge.PullRequestRecord{Number: 7, State: contracts.PullRequestOpen}))

	err := s.RefreshPullRequest("main", forge.PullRequestRecord{Number: 8, State: contracts.PullRequestClosed})
	if !errors.Is(err, forge.ErrPullRequestMismatch) {
		t.Fatalf("RefreshPullRequest error = %v, want ErrPullRequestMismatch", err)
	}
	if got, _ := s.FindSession("main"); got.PullRequestState != contracts.PullRequestOpen || got.PullRequest != 7 {
		t.Fatalf("record after a refused refresh = number %d state %v, want 7 open", got.PullRequest, got.PullRequestState)
	}
}

func TestRefreshPullRequestRollsBackWhenSaveFails(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	must(t, s.AddSessionInSlot(Session{Name: "main"}, nil))
	original := forge.PullRequestRecord{Number: 7, State: contracts.PullRequestOpen, Draft: true, URL: "https://example.test/pull/7"}
	must(t, s.RecordPullRequest("main", original))
	s.write = failEveryWrite

	err := s.RefreshPullRequest("main", forge.PullRequestRecord{Number: 7, State: contracts.PullRequestMerged, URL: "https://example.test/pull/7/merged"})
	if !errors.Is(err, errInjectedSave) {
		t.Fatalf("RefreshPullRequest error = %v, want the save failure", err)
	}
	if got, _ := s.FindSession("main"); got.PullRequestRecord() != original {
		t.Fatalf("memory after a failed refresh = %+v, want %+v", got.PullRequestRecord(), original)
	}
}

func TestRefreshPullRequestWithTheSameRecordDoesNotSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	must(t, s.AddSessionInSlot(Session{Name: "main"}, nil))
	record := forge.PullRequestRecord{Number: 7, State: contracts.PullRequestOpen, URL: "https://example.test/pull/7"}
	must(t, s.RecordPullRequest("main", record))

	saves := 0
	save := s.write
	s.write = func(name string, data []byte, mode os.FileMode) error {
		saves++
		return save(name, data, mode)
	}
	must(t, s.RefreshPullRequest("main", record))

	if saves != 0 {
		t.Fatalf("an unchanged refresh saved the state %d times, want 0", saves)
	}
}
