package host

import (
	"context"
	"log/slog"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestAnUnresumedSessionStaysPendingAndIsSignalledForTheNextStart(t *testing.T) {
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := store.RecordSelfRestart("alpha", time.Now(), time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var postponed []string
	resumeAfterSelfRestart(ctx, store, func(string, string) bool { return false }, func(string) string { return "reprends" }, func(session string) { postponed = append(postponed, session) }, slog.New(slog.DiscardHandler))
	pending, err := store.TakeRestartResumes()
	if err != nil || !slices.Equal(pending, []string{"alpha"}) {
		t.Fatalf("pending after an unresumed restart = %v, err %v, want alpha kept for the next start", pending, err)
	}
	if !slices.Equal(postponed, []string{"alpha"}) {
		t.Fatalf("postponed = %v, want the session signalled once", postponed)
	}
}
