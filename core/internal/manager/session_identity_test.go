package manager

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func TestSessionListJSONCarriesIncarnation(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "demo", ChannelID: "c1", Type: "text"}, nil); err != nil {
		t.Fatal(err)
	}
	persisted, ok := st.FindSession("demo")
	if !ok {
		t.Fatal("session demo missing")
	}

	h := &Handler{messages: clitext.NewMessages(), lang: i18n.English, st: st, folds: transcripts.NewCache(quietLog())}
	out, err := plainJSON(h.sessionListRun(context.Background(), contracts.Input{JSON: true}))
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct {
		Incarnation string `json:"incarnation"`
	}
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("unmarshal session list %q: %v", out, err)
	}
	if len(rows) != 1 || rows[0].Incarnation == "" || rows[0].Incarnation != persisted.Incarnation {
		t.Fatalf("session list incarnation = %+v, persisted = %q", rows, persisted.Incarnation)
	}
}

func TestSessionListJSONCarriesTheHostBranchAndAccountOfEachSession(t *testing.T) {
	h, _, _, wt, _, st := newTestHandler(t, "category")
	wt.branch = "session/alpha"
	st.Sessions = []state.Session{
		{Name: "alpha", Worktree: "/wt/alpha", Account: "work"},
		{Name: "beta", Host: "box", Account: "home"},
	}
	out, err := plainJSON(h.sessionListRun(context.Background(), contracts.Input{JSON: true}))
	if err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("not JSON: %v (%q)", err, out)
	}
	byName := make(map[string]map[string]any)
	for _, row := range rows {
		name, ok := row["name"].(string)
		if !ok {
			t.Fatalf("row without a string name: %v", row)
		}
		byName[name] = row
	}
	alpha, beta := byName["alpha"], byName["beta"]
	if alpha["host"] != "" || alpha["branch"] != "session/alpha" || alpha["account"] != "work" {
		t.Fatalf("alpha row = %v, want an empty host, branch session/alpha, account work", alpha)
	}
	if beta["host"] != "box" || beta["branch"] != "" || beta["account"] != "home" {
		t.Fatalf("beta row = %v, want host box, no local branch, account home", beta)
	}
}
