package movecmd

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove/relocation"
)

func TestACheckMovesNothing(t *testing.T) {
	mover := &askedMover{}
	if _, err := dispatch(t, mover, i18n.English, local(), "--name", "alpha", "--host", "spare", "--wait", "--check"); err != nil {
		t.Fatalf("check: %v", err)
	}
	want := relocation.Request{Session: "alpha", Host: "spare", Wait: true}
	if len(mover.asked) != 0 || len(mover.checked) != 1 || mover.checked[0] != want {
		t.Fatalf("moved = %+v, checked = %+v, want only the check of %+v", mover.asked, mover.checked, want)
	}
}

func TestACheckTellsWhatTheMoveWouldDo(t *testing.T) {
	refusal := "the session is in a turn or has messages waiting: move it between two turns"
	for _, tc := range []struct {
		name     string
		host     string
		forecast relocation.Forecast
		text     string
		view     map[string]any
	}{
		{
			"possible now", thisMachine,
			relocation.Forecast{},
			"session alpha can move to here",
			map[string]any{"session": "alpha", "host": "here", "possible": true, "afterTurn": false},
		},
		{
			"possible after the turn", "spare",
			relocation.Forecast{AfterTurn: true, ApprovalPending: true, Uncommitted: &sessionmove.Uncommitted{}},
			"session alpha could move to spare when this turn ends",
			map[string]any{"session": "alpha", "host": "spare", "possible": true, "afterTurn": true, "pendingApproval": true},
		},
		{
			"refused", "spare",
			relocation.Forecast{Refusal: relocation.ErrBusy},
			refusal,
			map[string]any{
				"session": "alpha", "host": "spare", "possible": false, "afterTurn": false,
				"reason": string(clitext.HostFaultMoveBusy), "message": refusal,
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mover := &askedMover{forecast: tc.forecast}
			args := []string{"--name", "alpha", "--host", tc.host, "--check"}
			text, err := dispatch(t, mover, i18n.English, local(), args...)
			if err != nil || text != tc.text {
				t.Fatalf("text = %q, %v, want %q", text, err, tc.text)
			}
			encoded, err := dispatchAs(t, mover, i18n.English, local(), true, args...)
			if err != nil {
				t.Fatal(err)
			}
			requireView(t, encoded, tc.view, tc.forecast.Uncommitted != nil)
		})
	}
}

func TestACheckShowsTheAgentTheWaitAndTheResume(t *testing.T) {
	yes := true
	mover := &askedMover{forecast: relocation.Forecast{
		AfterTurn: true,
		Resumes:   true,
		Agent:     &relocation.Agent{Name: "vendor", Installed: &yes, Account: "perso", AccountAvailable: &yes},
		Awaited:   &relocation.Awaiting{Session: "alpha", Remaining: 20*time.Second + 400*time.Millisecond, Estimated: true},
	}}
	args := []string{"--name", "alpha", "--host", "spare", "--wait", "--check"}
	encoded, err := dispatchAs(t, mover, i18n.English, local(), true, args...)
	if err != nil {
		t.Fatal(err)
	}
	requireView(t, encoded, map[string]any{
		"session": "alpha", "host": "spare", "possible": true, "afterTurn": true, "resumesConversation": true,
		"agent":   map[string]any{"name": "vendor", "installed": true, "account": "perso", "accountAvailable": true},
		"awaited": map[string]any{"session": "alpha", "seconds": float64(21)},
	}, false)
}

func TestACheckLeavesOutTheSecondsWhenNoEstimateExists(t *testing.T) {
	mover := &askedMover{forecast: relocation.Forecast{AfterTurn: true, Awaited: &relocation.Awaiting{Session: "alpha"}}}
	encoded, err := dispatchAs(t, mover, i18n.English, local(), true, "--name", "alpha", "--host", "spare", "--check")
	if err != nil {
		t.Fatal(err)
	}
	requireView(t, encoded, map[string]any{
		"session": "alpha", "host": "spare", "possible": true, "afterTurn": true,
		"awaited": map[string]any{"session": "alpha"},
	}, false)
}

func requireView(t *testing.T, encoded string, want map[string]any, withFiles bool) {
	t.Helper()
	var view map[string]any
	if err := json.Unmarshal([]byte(encoded), &view); err != nil {
		t.Fatalf("%s: %v", encoded, err)
	}
	_, hasFiles := view["uncommitted"]
	delete(view, "uncommitted")
	got, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}
	expected, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, expected) || hasFiles != withFiles {
		t.Fatalf("view = %s, want %s and uncommitted files %v", encoded, expected, withFiles)
	}
}
