package bridge

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"
)

func TestSkillSessionSyncsTheProjectionBeforeANativeBackendTurnsSkillsOff(t *testing.T) {
	calls := 0
	s := testSkillSession(testLogger(), nativeBackend{}, t.TempDir())
	s.offered.Projection = Projection{Dir: t.TempDir(), Sync: func() (ProjectionReport, error) {
		calls++
		return ProjectionReport{}, nil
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
	s := testSkillSession(testLogger(), nativeBackend{}, t.TempDir())
	s.offered.Projection = Projection{Dir: t.TempDir(), Sync: func() (ProjectionReport, error) {
		calls++
		return ProjectionReport{}, nil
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
	s := testSkillSession(testLogger(), nativeBackend{}, t.TempDir())
	s.offered.Projection = Projection{Dir: t.TempDir(), Sync: func() (ProjectionReport, error) {
		return ProjectionReport{}, failure
	}}
	_, err := s.resolve()
	if !errors.Is(err, errSkillsOff) || errors.Is(err, failure) {
		t.Fatalf("resolve err = %v, want only the native errSkillsOff: a failed projection never blocks the turn", err)
	}
}

func TestSkillSessionLogsAnUnseenSkillOncePerChange(t *testing.T) {
	var out bytes.Buffer
	s := testSkillSession(slog.New(slog.NewTextHandler(&out, nil)), nativeBackend{}, t.TempDir())
	report := ProjectionReport{Unseen: []string{"private-plan"}}
	s.offered.Projection = Projection{Dir: t.TempDir(), Sync: func() (ProjectionReport, error) {
		return report, nil
	}}
	for range 3 {
		if _, err := s.resolve(); !errors.Is(err, errSkillsOff) {
			t.Fatalf("resolve err = %v, want errSkillsOff", err)
		}
	}
	if n := strings.Count(out.String(), "private-plan"); n != 1 {
		t.Fatalf("unseen skill logged %d times over three identical turns, want once: %s", n, out.String())
	}
}

func TestSkillSessionDoesNotLogAProjectionWithoutUnseenSkills(t *testing.T) {
	var out bytes.Buffer
	s := testSkillSession(slog.New(slog.NewTextHandler(&out, nil)), nativeBackend{}, t.TempDir())
	s.offered.Projection = Projection{Dir: t.TempDir(), Sync: func() (ProjectionReport, error) {
		return ProjectionReport{}, nil
	}}
	if _, err := s.resolve(); !errors.Is(err, errSkillsOff) {
		t.Fatalf("resolve err = %v, want errSkillsOff", err)
	}
	if out.Len() != 0 {
		t.Fatalf("a projection with nothing to report logged: %s", out.String())
	}
}

func TestSkillSessionLogsASetAsideCopyOncePerChange(t *testing.T) {
	var out bytes.Buffer
	s := testSkillSession(slog.New(slog.NewTextHandler(&out, nil)), nativeBackend{}, t.TempDir())
	report := ProjectionReport{SetAside: []string{".kept/lead/web-1"}}
	s.offered.Projection = Projection{Dir: t.TempDir(), Sync: func() (ProjectionReport, error) {
		return report, nil
	}}
	for range 3 {
		if _, err := s.resolve(); !errors.Is(err, errSkillsOff) {
			t.Fatalf("resolve err = %v, want errSkillsOff", err)
		}
	}
	if n := strings.Count(out.String(), ".kept/lead/web-1"); n != 1 {
		t.Fatalf("set-aside copy logged %d times over three identical turns, want once: %s", n, out.String())
	}
	report = ProjectionReport{SetAside: []string{".kept/lead/web-1", ".kept/lead/web-2"}}
	if _, err := s.resolve(); !errors.Is(err, errSkillsOff) {
		t.Fatalf("resolve err = %v, want errSkillsOff", err)
	}
	if n := strings.Count(out.String(), ".kept/lead/web-2"); n != 1 {
		t.Fatalf("new set-aside copy logged %d times, want once: %s", n, out.String())
	}
}
