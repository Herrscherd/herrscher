package state

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAFailedChangeLeavesTheExecutionDefaultsAsTheyWere(t *testing.T) {
	st, err := LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetExecutionDefaults(ExecutionDefaults{ApprovalWait: 2 * time.Minute, Mode: "accept-edits", SessionCost: 3}); err != nil {
		t.Fatal(err)
	}
	refusal := errors.New("refused")
	if _, err := st.ChangeExecutionDefaults(func(ExecutionDefaults) (ExecutionDefaults, error) {
		return ExecutionDefaults{}, refusal
	}); !errors.Is(err, refusal) {
		t.Fatalf("ChangeExecutionDefaults error = %v, want %v", err, refusal)
	}
	want := ExecutionDefaults{ApprovalWait: 2 * time.Minute, Mode: "accept-edits", SessionCost: 3}
	if got := st.ExecutionDefaults(); got != want {
		t.Fatalf("defaults = %+v after a refused change, want %+v", got, want)
	}
}

func TestAChangeIsComputedFromTheDefaultsItReplaces(t *testing.T) {
	st, err := LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetExecutionDefaults(ExecutionDefaults{ApprovalWait: 2 * time.Minute, SessionCost: 3}); err != nil {
		t.Fatal(err)
	}
	next, err := st.ChangeExecutionDefaults(func(current ExecutionDefaults) (ExecutionDefaults, error) {
		current.Mode = "accept-edits"
		return current, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	want := ExecutionDefaults{ApprovalWait: 2 * time.Minute, Mode: "accept-edits", SessionCost: 3}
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
