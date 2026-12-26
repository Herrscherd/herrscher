package sessionview_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/coordination"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionview"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

type fakeBranches struct {
	branch string
	hang   bool
	reads  int
}

func (f *fakeBranches) Branch(name string) string { return "named/" + name }

func (f *fakeBranches) BranchAt(ctx context.Context, _ string) (string, error) {
	f.reads++
	if f.hang {
		<-ctx.Done()
		return "", ctx.Err()
	}
	return f.branch, nil
}

type fakeTurns struct {
	started    map[string]time.Time
	activities map[string]string
}

func (f fakeTurns) TurnStartedAt(name string) (time.Time, bool) {
	at, running := f.started[name]
	return at, running
}

func (f fakeTurns) ActivityOf(name string) (string, bool) {
	text, shown := f.activities[name]
	return text, shown
}

type rig struct {
	store        *state.State
	journals     string
	tallies      *transcripts.Cache
	branches     *fakeBranches
	turns        fakeTurns
	coordination map[string]coordination.View
}

func newRig(t *testing.T, sessions ...state.Session) *rig {
	t.Helper()
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	store.Sessions = sessions
	return &rig{
		store:    store,
		journals: t.TempDir(),
		tallies:  transcripts.NewCache(slog.New(slog.DiscardHandler)),
		branches: &fakeBranches{},
	}
}

func (r *rig) view() *sessionview.View {
	return sessionview.New(sessionview.Needs{
		Store:    r.store,
		Tallies:  r.tallies,
		Journals: r.journals,
		Branches: r.branches,
		Turns:    r.turns,
		Coordination: func(name string) (coordination.View, bool) {
			view, coordinated := r.coordination[name]
			return view, coordinated
		},
		Channel: func(session state.Session) string { return "#" + session.ChannelID },
		Log:     slog.New(slog.DiscardHandler),
	})
}

func (r *rig) journal(name string) string {
	return transcripts.Path(r.journals, name)
}

func (r *rig) said(t *testing.T, name string, entries ...transcripts.Entry) {
	t.Helper()
	for idx := range entries {
		if err := transcripts.Append(slog.New(slog.DiscardHandler), r.journal(name), entries[idx]); err != nil {
			t.Fatal(err)
		}
	}
}

func (r *rig) listJSON(t *testing.T) string {
	t.Helper()
	return printed(t, cli.Rows(r.view().DetailedRows(t.Context())))
}

func (r *rig) listed(t *testing.T) []map[string]any {
	t.Helper()
	var rows []map[string]any
	out := r.listJSON(t)
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("not JSON: %v (%q)", err, out)
	}
	return rows
}

func (r *rig) row(t *testing.T, name string) protocol.SessionRow {
	t.Helper()
	for _, row := range r.view().DetailedRows(t.Context()) {
		if row.Name == name {
			return row
		}
	}
	t.Fatalf("no row for %q", name)
	return protocol.SessionRow{}
}

func recordedRow(t *testing.T, session state.Session) protocol.SessionRow {
	t.Helper()
	return newRig(t, session).row(t, session.Name)
}

func printed(t *testing.T, value any) string {
	t.Helper()
	out, err := cli.Render(clitext.NewMessages(), cli.JSONText(value), nil, true, i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func objectIn(t *testing.T, row map[string]any, key string) map[string]any {
	t.Helper()
	object, present := row[key].(map[string]any)
	if !present {
		t.Fatalf("row has no %s object: %v", key, row)
	}
	return object
}

func requireAbsent(t *testing.T, row map[string]any, key string) {
	t.Helper()
	if value, present := row[key]; present {
		t.Fatalf("row carries %s = %v, want it absent", key, value)
	}
}
