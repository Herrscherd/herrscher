package host

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func grantedAt(t *testing.T, now time.Time, approvals int) (contracts.Result, error) {
	t.Helper()
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	for range approvals {
		if err := st.RecordApproval(now); err != nil {
			t.Fatal(err)
		}
	}
	return approveGrantedRun(st)(context.Background(), contracts.Input{})
}

func TestGrantedTextCountsTodaysApprovals(t *testing.T) {
	res, err := grantedAt(t, time.Now(), 2)
	if err != nil {
		t.Fatal(err)
	}
	got, err := renderResult(res, false)
	if err != nil {
		t.Fatal(err)
	}
	if got != "2" {
		t.Fatalf("granted = %q, want 2", got)
	}
}

func TestGrantedJSONCarriesTheCount(t *testing.T) {
	res, err := grantedAt(t, time.Now(), 1)
	if err != nil {
		t.Fatal(err)
	}
	got, err := renderResult(res, true)
	if err != nil {
		t.Fatal(err)
	}
	if got != `{"granted":1}` {
		t.Fatalf("granted JSON = %s, want granted 1", got)
	}
}
