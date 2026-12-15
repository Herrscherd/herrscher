package state

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/atomicfile"
)

func TestSaveSkipsWriteWhenTheEncodedBytesAreUnchanged(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	must(t, s.AddSessionInSlot(Session{Name: "main"}, nil))
	var writes int
	s.write = func(name string, data []byte, perm os.FileMode) error {
		writes++
		return atomicfile.Write(name, data, perm)
	}

	must(t, s.Save())
	must(t, s.Save())

	if writes != 0 {
		t.Fatalf("writes = %d for two saves of an unchanged state, want 0", writes)
	}
}

func TestWritesNeverRegressToAnOlderSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	must(t, s.AddSessionInSlot(Session{Name: "main"}, nil))
	var written int
	s.write = func(name string, data []byte, perm os.FileMode) error {
		var doc struct {
			Sessions []Session `json:"sessions"`
		}
		if err := json.Unmarshal(data, &doc); err != nil {
			t.Errorf("unreadable snapshot: %v", err)
			return nil
		}
		seq, err := strconv.Atoi(doc.Sessions[0].ResumeToken)
		if err != nil {
			t.Errorf("unreadable token: %v", err)
			return nil
		}
		if seq < written {
			t.Errorf("snapshot %d written after snapshot %d", seq, written)
		}
		written = seq
		time.Sleep(100 * time.Microsecond)
		return atomicfile.Write(name, data, perm)
	}

	const commits = 50
	var staged int
	var wg sync.WaitGroup
	for range commits {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := s.commit(func() (func(), bool) {
				staged++
				s.Sessions[0].ResumeToken = strconv.Itoa(staged)
				return func() {}, true
			})
			if err != nil {
				t.Errorf("commit: %v", err)
			}
		}()
	}
	wg.Wait()

	reloaded, err := LoadState(path)
	must(t, err)
	if got, _ := reloaded.FindSession("main"); got.ResumeToken != strconv.Itoa(commits) {
		t.Fatalf("disk token = %q after %d commits, want the newest %d", got.ResumeToken, commits, commits)
	}
}

func TestFlushReturnsTheErrorOfTheWriteThatCoversItsGeneration(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	must(t, s.AddSessionInSlot(Session{Name: "main"}, nil))
	var calls int
	s.write = func(name string, data []byte, perm os.FileMode) error {
		calls++
		if calls == 1 {
			return errInjectedSave
		}
		return atomicfile.Write(name, data, perm)
	}

	s.mu.Lock()
	s.Sessions[0].ResumeToken = "first"
	older, err := s.stageLocked()
	must(t, err)
	s.Sessions[0].ResumeToken = "second"
	newer, err := s.stageLocked()
	must(t, err)
	s.mu.Unlock()

	if err := s.flush(newer); !errors.Is(err, errInjectedSave) {
		t.Fatalf("flush of the newer generation = %v, want the save failure", err)
	}
	if err := s.flush(older); !errors.Is(err, errInjectedSave) {
		t.Fatalf("flush of the older generation = %v, want the error of the write that covers it", err)
	}
	if calls != 1 {
		t.Fatalf("writes = %d, want the older generation to reuse the recorded outcome", calls)
	}
}

func TestFinishedTurnAndResumeTokenAreStoredInOneSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	must(t, s.AddSessionInSlot(Session{Name: "main", ResumeToken: "old", InterruptedTurn: "turn-1"}, nil))
	var writes int
	s.write = func(name string, data []byte, perm os.FileMode) error {
		writes++
		return atomicfile.Write(name, data, perm)
	}

	must(t, s.SetFinishedTurnAndResumeToken("main", "turn-1", "new"))

	if writes != 1 {
		t.Fatalf("saves = %d, want exactly 1 for the finished turn and the token", writes)
	}
	reloaded, err := LoadState(path)
	must(t, err)
	if got, _ := reloaded.FindSession("main"); got.FinishedTurn != "turn-1" || got.ResumeToken != "new" {
		t.Fatalf("file = finished %q, token %q, want turn-1 and new", got.FinishedTurn, got.ResumeToken)
	}
}

func TestSaveWritesTheBytesAgainAfterAFailedWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	must(t, s.AddSessionInSlot(Session{Name: "main", ResumeToken: "old"}, nil))
	var calls int
	s.write = func(name string, data []byte, perm os.FileMode) error {
		calls++
		if calls == 1 {
			return errInjectedSave
		}
		return atomicfile.Write(name, data, perm)
	}

	if err := s.SetResumeToken("main", "new"); !errors.Is(err, errInjectedSave) {
		t.Fatalf("SetResumeToken error = %v, want the save failure", err)
	}
	if calls != 2 {
		t.Fatalf("writes = %d, want the reverted state written again after the failure", calls)
	}
}

func TestSaveRewritesAFileRemovedOutsideTheProcess(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	must(t, s.AddSessionInSlot(Session{Name: "main"}, nil))
	must(t, os.Remove(path))

	must(t, s.Save())

	if _, err := os.Stat(path); err != nil {
		t.Fatalf("state file after Save of an unchanged state: %v, want it rewritten", err)
	}
}

func TestFailedWriteDoesNotOverwriteAConcurrentNewerValue(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	must(t, s.AddSessionInSlot(Session{Name: "main", ResumeToken: "old"}, nil))
	var calls int
	s.write = func(name string, data []byte, perm os.FileMode) error {
		calls++
		if calls == 1 {
			s.mu.Lock()
			s.Sessions[0].ResumeToken = "newer"
			s.mu.Unlock()
			return errInjectedSave
		}
		return atomicfile.Write(name, data, perm)
	}

	if err := s.SetResumeToken("main", "first"); !errors.Is(err, errInjectedSave) {
		t.Fatalf("SetResumeToken error = %v, want the save failure", err)
	}
	if got, _ := s.FindSession("main"); got.ResumeToken != "newer" {
		t.Fatalf("memory token = %q after a failed write, want the concurrent newer value", got.ResumeToken)
	}
	reloaded, err := LoadState(path)
	must(t, err)
	if got, _ := reloaded.FindSession("main"); got.ResumeToken != "newer" {
		t.Fatalf("disk token = %q, want the concurrent newer value", got.ResumeToken)
	}
}

func TestAFailedRevertIsReportedWithTheWriteError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	must(t, s.AddSessionInSlot(Session{Name: "main", ResumeToken: "old"}, nil))
	errRevert := errors.New("injected revert failure")
	var calls int
	s.write = func(name string, data []byte, perm os.FileMode) error {
		calls++
		switch calls {
		case 1:
			return errInjectedSave
		case 2:
			return errRevert
		}
		return atomicfile.Write(name, data, perm)
	}

	err := s.SetResumeToken("main", "new")
	if !errors.Is(err, errInjectedSave) {
		t.Fatalf("SetResumeToken error = %v, want the write failure", err)
	}
	if !errors.Is(err, errRevert) {
		t.Fatalf("SetResumeToken error = %v, want the revert failure too", err)
	}
	if strings.Contains(err.Error(), "\n") {
		t.Fatalf("SetResumeToken error spans lines: %q", err.Error())
	}
}
