package host

import (
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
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
	got, err := cli.Render(clitext.NewMessages(), contracts.DataResult(grantedToday{Granted: st.ApprovalsOn(now)}), nil, false, i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	if got != "2" {
		t.Fatalf("granted = %q, want 2", got)
	}
}

func TestGrantedJSONCarriesTheCount(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.Local)
	if err := st.RecordApproval(now); err != nil {
		t.Fatal(err)
	}
	got, err := cli.Render(clitext.NewMessages(), contracts.DataResult(grantedToday{Granted: st.ApprovalsOn(now)}), nil, true, i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	if got != `{"granted":1}` {
		t.Fatalf("granted JSON = %s, want granted 1", got)
	}
}
