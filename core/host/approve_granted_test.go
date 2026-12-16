package host

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestGrantedTextCountsTodaysApprovals(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.Local)
	for range 2 {
		if err := st.RecordApproval(now); err != nil {
			t.Fatal(err)
		}
	}
	got, err := grantedText(st, now, false)
	if err != nil {
		t.Fatal(err)
	}
	if got != "2" {
		t.Fatalf("grantedText = %q, want 2", got)
	}
}

func TestGrantedJSONCarriesTheCount(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.Local)
	if err := st.RecordApproval(now); err != nil {
		t.Fatal(err)
	}
	got, err := grantedText(st, now, true)
	if err != nil {
		t.Fatal(err)
	}
	if got != `{"granted":1}` {
		t.Fatalf("grantedText JSON = %s, want granted 1", got)
	}
}
