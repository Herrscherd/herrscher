package state

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/approval"
)

func TestAFailedChangeLeavesTheExecutionDefaultsAsTheyWere(t *testing.T) {
	st, err := LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetExecutionDefaults(approval.ExecutionDefaults{ApprovalWait: 2 * time.Minute, Mode: "accept-edits", SessionCost: 3, Subagents: true, Subscriptions: true}); err != nil {
		t.Fatal(err)
	}
	refusal := errors.New("refused")
	if _, err := st.ChangeExecutionDefaults(func(approval.ExecutionDefaults) (approval.ExecutionDefaults, error) {
		return approval.ExecutionDefaults{}, refusal
	}); !errors.Is(err, refusal) {
		t.Fatalf("ChangeExecutionDefaults error = %v, want %v", err, refusal)
	}
	want := approval.ExecutionDefaults{ApprovalWait: 2 * time.Minute, Mode: "accept-edits", SessionCost: 3, Subagents: true, Subscriptions: true}
	if got := st.ExecutionDefaults(); got != want {
		t.Fatalf("defaults = %+v after a refused change, want %+v", got, want)
	}
}

func TestAChangeIsComputedFromTheDefaultsItReplaces(t *testing.T) {
	st, err := LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = st.SetExecutionDefaults(approval.ExecutionDefaults{ApprovalWait: 2 * time.Minute, SessionCost: 3, Subagents: true, Subscriptions: true}); err != nil {
		t.Fatal(err)
	}
	next, err := st.ChangeExecutionDefaults(func(current approval.ExecutionDefaults) (approval.ExecutionDefaults, error) {
		current.Mode = "accept-edits"
		return current, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	want := approval.ExecutionDefaults{ApprovalWait: 2 * time.Minute, Mode: "accept-edits", SessionCost: 3, Subagents: true, Subscriptions: true}
	if next != want || st.ExecutionDefaults() != want {
		t.Fatalf("change returned %+v and stored %+v, want %+v", next, st.ExecutionDefaults(), want)
	}
}

func TestAnUnknownStoredModeFallsBackToAsk(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, []byte(`{"defaultApprovalMode":"loose","defaultSessionCost":2}`), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	got := st.ExecutionDefaults()
	if got.Mode != "" || got.SessionCost != 2 {
		t.Fatalf("defaults = %+v, want no mode (ask) and the stored cost 2", got)
	}
}

func TestAKnownStoredModeIsKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, []byte(`{"defaultApprovalMode":"accept-edits"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := st.ExecutionDefaults().Mode; got != "accept-edits" {
		t.Fatalf("mode = %q, want accept-edits", got)
	}
}

func TestAnIdenticalChangeNeitherSavesNorChangesTheDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	want := approval.ExecutionDefaults{ApprovalWait: 2 * time.Minute, Mode: "accept-edits", SessionCost: 3, Subagents: true, Subscriptions: true}
	if err := st.SetExecutionDefaults(want); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ChangeExecutionDefaults(func(approval.ExecutionDefaults) (approval.ExecutionDefaults, error) {
		return want, nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("an identical change rewrote the state file: stat error %v", err)
	}
}

func TestConcurrentChangesToDifferentFieldsBothSurvive(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		if _, changeErr := st.ChangeExecutionDefaults(func(current approval.ExecutionDefaults) (approval.ExecutionDefaults, error) {
			current.Mode = "accept-edits"
			return current, nil
		}); changeErr != nil {
			t.Error(changeErr)
		}
	}()
	go func() {
		defer wg.Done()
		if _, changeErr := st.ChangeExecutionDefaults(func(current approval.ExecutionDefaults) (approval.ExecutionDefaults, error) {
			current.SessionCost = 7
			return current, nil
		}); changeErr != nil {
			t.Error(changeErr)
		}
	}()
	wg.Wait()
	reloaded, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	want := approval.ExecutionDefaults{ApprovalWait: approval.DefaultWait, Mode: "accept-edits", SessionCost: 7, Subagents: true, Subscriptions: true}
	if got := reloaded.ExecutionDefaults(); got != want {
		t.Fatalf("after two concurrent changes the file holds %+v, want both %+v", got, want)
	}
}

func TestAHandEditedOutOfBoundsWaitAndCostAreClampedWithAWarning(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, []byte(`{"approvalTimeout":"45m0s","defaultSessionCost":5000}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var logged bytes.Buffer
	st, err := LoadState(path, Logger(slog.New(slog.NewTextHandler(&logged, nil))))
	if err != nil {
		t.Fatal(err)
	}
	want := approval.ExecutionDefaults{ApprovalWait: approval.MaxWait, SessionCost: approval.MaxSessionCost, Subagents: true, Subscriptions: true}
	if got := st.ExecutionDefaults(); got != want {
		t.Fatalf("defaults = %+v, want the clamped %+v", got, want)
	}
	for _, field := range []string{"approval wait", "session cost"} {
		if !strings.Contains(logged.String(), field) {
			t.Fatalf("the daemon log does not warn about the %s: %q", field, logged.String())
		}
	}
}

func TestALearnedSkillsDefaultSurvivesAReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = st.ChangeExecutionDefaults(func(current approval.ExecutionDefaults) (approval.ExecutionDefaults, error) {
		current.LearnedSkills = approval.SwitchOff
		return current, nil
	}); err != nil {
		t.Fatal(err)
	}
	reloaded, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := reloaded.ExecutionDefaults().LearnedSkills; got != approval.SwitchOff {
		t.Fatalf("after a reload learned skills = %q, want %q", got, approval.SwitchOff)
	}
}

func TestAnUnknownStoredLearnedSkillsFallsBackToThePluginDefault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, []byte(`{"learnedSkills":"maybe"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var logged bytes.Buffer
	st, err := LoadState(path, Logger(slog.New(slog.NewTextHandler(&logged, nil))))
	if err != nil {
		t.Fatal(err)
	}
	if got := st.ExecutionDefaults().LearnedSkills; got != "" {
		t.Fatalf("learned skills = %q, want the plugin default", got)
	}
	if !strings.Contains(logged.String(), "learned-skills") {
		t.Fatalf("the daemon log does not warn about learned-skills: %q", logged.String())
	}
}
