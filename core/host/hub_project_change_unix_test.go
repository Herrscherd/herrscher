//go:build unix

package host

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/projects"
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
		if err := store.AddProject(projects.Project{Name: project, Repos: []string{"api"}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "s1", Vendor: backendfixture.Kind, Worktree: t.TempDir(), Project: "shop", Repo: "api", Archived: true}, nil); err != nil {
		t.Fatal(err)
	}
	return statePath
}

func awaitEvent(t *testing.T, events <-chan daemonlink.Event, kind contracts.EventType) daemonlink.Event {
	t.Helper()
	limit := time.After(30 * time.Second)
	for {
		select {
		case event, open := <-events:
			if !open {
				t.Fatalf("the events socket closed before a %s event", kind)
			}
			if event.Body != nil && event.Body.Type() == kind {
				return event
			}
		case <-limit:
			t.Fatalf("no %s event reached the events socket", kind)
		}
	}
}

func TestTheHubPublishesAProjectChangeOnItsEventsSocket(t *testing.T) {
	statePath, layout := movableSessionState(t), isolatedRuntimeDir(t)
	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan error, 1)
	go func() {
		ended <- RunHub(ctx, clitext.NewMessages(), nil, nil, Options{StatePath: statePath, Runtime: layout, Warnings: io.Discard})
	}()
	defer func() {
		cancel()
		if stopped := <-ended; stopped != nil && !errors.Is(stopped, context.Canceled) {
			t.Errorf("RunHub = %v", stopped)
		}
	}()
	socket := daemonlink.CommandPath(layout, "inst")
	awaitSocket(t, socket, ended)
	events, err := daemonlink.Subscribe(ctx, layout, "inst", protocol.EventCursor{Session: "s1"})
	if err != nil {
		t.Fatal(err)
	}
	awaitEvent(t, events, contracts.EventCaughtUp)
	if _, err := daemonlink.Dispatch(ctx, layout, socket, []string{"session", "set-project", "--name", "s1", "--project", "lib"}); err != nil {
		t.Fatalf("set-project = %v", err)
	}
	event := awaitEvent(t, events, contracts.EventProject)
	project := eventview.BodyAs[contracts.ProjectEvent](event.Body)
	if event.Session != "s1" || project.Project != "lib" {
		t.Fatalf("event = %+v, want the move of s1 to lib", event)
	}
}
