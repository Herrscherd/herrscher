//go:build unix

package host

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func movableSessionState(t *testing.T) string {
	t.Helper()
	stateDir := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", stateDir)
	statePath := filepath.Join(stateDir, "state.json")
	store := state.NewState(statePath)
	if err := store.SetInstanceID("inst"); err != nil {
		t.Fatal(err)
	}
	for _, project := range []string{"shop", "lib"} {
		if err := store.AddProject(state.Project{Name: project, Repos: []string{"api"}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.AddSession(state.Session{Person: state.LocalPersonID, Name: "s1", Vendor: backendfixture.Kind, Worktree: t.TempDir(), Project: "shop", Repo: "api", Archived: true}); err != nil {
		t.Fatal(err)
	}
	return statePath
}

func awaitProjectEvent(t *testing.T, events <-chan DaemonEvent) DaemonEvent {
	t.Helper()
	limit := time.After(30 * time.Second)
	for {
		select {
		case event, open := <-events:
			if !open {
				t.Fatal("the events socket closed before the project event")
			}
			if event.T == eventwire.EventProject {
				return event
			}
		case <-limit:
			t.Fatal("no project event reached the events socket")
		}
	}
}

func awaitCaughtUp(t *testing.T, events <-chan DaemonEvent) {
	t.Helper()
	limit := time.After(30 * time.Second)
	for {
		select {
		case event, open := <-events:
			if !open {
				t.Fatal("the events socket closed before it caught up")
			}
			if event.T == eventwire.EventCaughtUp {
				return
			}
		case <-limit:
			t.Fatal("the events socket never caught up")
		}
	}
}

func TestTheHubPublishesAProjectChangeOnItsEventsSocket(t *testing.T) {
	statePath, layout := movableSessionState(t), isolatedRuntimeDir(t)
	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan error, 1)
	go func() {
		ended <- RunHub(ctx, clitext.NewMessages(), NewMessages(), nil, nil, Options{StatePath: statePath, Runtime: layout, Warnings: io.Discard})
	}()
	defer func() {
		cancel()
		if stopped := <-ended; stopped != nil && !errors.Is(stopped, context.Canceled) {
			t.Errorf("RunHub = %v", stopped)
		}
	}()
	socket := CommandSocketPathIn(layout, "inst")
	awaitSocket(t, socket, ended)
	events, err := SubscribeSessionEvents(ctx, NewMessages(), layout, "inst", EventCursor{Session: "s1"})
	if err != nil {
		t.Fatal(err)
	}
	awaitCaughtUp(t, events)
	if _, _, err := dispatchLiveCommand(ctx, newHostMessages(), layout, socket, []string{"session", "set-project", "--name", "s1", "--project", "lib"}); err != nil {
		t.Fatalf("set-project = %v", err)
	}
	if event := awaitProjectEvent(t, events); event.Session != "s1" || event.Project != "lib" {
		t.Fatalf("event = %+v, want the move of s1 to lib", event)
	}
}
