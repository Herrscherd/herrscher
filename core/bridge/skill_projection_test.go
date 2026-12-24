package bridge

import (
	"errors"
	"testing"
)

func TestSkillSessionSyncsTheProjectionBeforeANativeBackendTurnsSkillsOff(t *testing.T) {
	calls := 0
	s := newSkillSession(testLogger(), nativeBackend{}, t.TempDir(), nil)
	s.projection = Projection{Dir: t.TempDir(), Sync: func() ([]string, error) {
		calls++
		return nil, nil
	}}
	if _, err := s.resolve(); !errors.Is(err, errSkillsOff) {
		t.Fatalf("resolve err = %v, want errSkillsOff for a native backend", err)
	}
	if calls != 1 {
		t.Fatalf("sync ran %d times, want once before the native check", calls)
	}
}

func TestSkillSessionRunsTheProjectionSyncOnEveryTurn(t *testing.T) {
	calls := 0
	s := newSkillSession(testLogger(), nativeBackend{}, t.TempDir(), nil)
	s.projection = Projection{Dir: t.TempDir(), Sync: func() ([]string, error) {
		calls++
		return nil, nil
	}}
	for range 3 {
		if _, err := s.resolve(); !errors.Is(err, errSkillsOff) {
			t.Fatalf("resolve err = %v, want errSkillsOff", err)
		}
	}
	if calls != 3 {
		t.Fatalf("sync ran %d times over three turns, want three", calls)
	}
}

func TestSkillSessionKeepsTheTurnWhenTheProjectionFails(t *testing.T) {
	failure := errors.New("state unreadable")
	s := newSkillSession(testLogger(), nativeBackend{}, t.TempDir(), nil)
	s.projection = Projection{Dir: t.TempDir(), Sync: func() ([]string, error) {
		return nil, failure
	}}
	_, err := s.resolve()
	if !errors.Is(err, errSkillsOff) || errors.Is(err, failure) {
		t.Fatalf("resolve err = %v, want only the native errSkillsOff: a failed projection never blocks the turn", err)
	}
}
