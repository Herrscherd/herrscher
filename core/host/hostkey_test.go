package host

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func placerWithSession(t *testing.T, h fleet.Host) hostPlacer {
	t.Helper()
	p := placerWith(t, h, "")
	if err := p.st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: h.Name + "-run-a", Host: h.Name}, nil); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPlacerRefusesAChangedHostKeyBeforeAnyConnection(t *testing.T) {
	p := placerWith(t, fleet.Host{AllProjects: true, Name: "build1", SSH: "me@build1", Workspace: "/srv/work", Bin: "/srv/bin/herrscher", HostKey: "SHA256:old", KnownHosts: "/nowhere", KeyChanged: "SHA256:new"}, "")
	_, err := p.Ready(t.Context(), "build1")
	if !errors.Is(err, errHostKeyChanged) {
		t.Fatalf("a host whose key changed must refuse new sessions, got %v", err)
	}
}

func TestPlacerRefusesAFullHostUnderRefuse(t *testing.T) {
	p := placerWithSession(t, fleet.Host{AllProjects: true, Name: "build1", SSH: "me@build1", Workspace: "/srv/work", Bin: "/srv/bin/herrscher", MaxSessions: 1})
	if _, err := p.Ready(t.Context(), "build1"); !errors.Is(err, fleet.ErrFull) {
		t.Fatalf("a host at its cap must refuse under the default policy, got %v", err)
	}
}

func TestPlacerAdmitsBelowTheCap(t *testing.T) {
	p := placerWithSession(t, fleet.Host{AllProjects: true, Name: "build1", SSH: "me@build1", Workspace: "/srv/work", Bin: "/srv/bin/herrscher", MaxSessions: 2})
	if _, err := p.Ready(t.Context(), "build1"); err != nil {
		t.Fatalf("a host below its cap must take a session, got %v", err)
	}
}

func TestPlacerWaitsForARoomWhenAskedTo(t *testing.T) {
	p := placerWithSession(t, fleet.Host{AllProjects: true, Name: "build1", SSH: "me@build1", Workspace: "/srv/work", Bin: "/srv/bin/herrscher", MaxSessions: 1, WhenFull: fleet.FullWait})
	p.pollInterval = 5 * time.Millisecond
	p.waitLimit = 5 * time.Second
	ready := make(chan error, 1)
	go func() {
		_, err := p.Ready(t.Context(), "build1")
		ready <- err
	}()
	waitForQueue(t, p, "build1", 1)
	if _, err := p.st.RemoveSession("build1-run-a"); err != nil {
		t.Fatal(err)
	}
	if err := <-ready; err != nil {
		t.Fatalf("a waiting session must start once a slot frees, got %v", err)
	}
}

func TestPlacerGivesUpWaitingAtTheLimit(t *testing.T) {
	p := placerWithSession(t, fleet.Host{AllProjects: true, Name: "build1", SSH: "me@build1", Workspace: "/srv/work", Bin: "/srv/bin/herrscher", MaxSessions: 1, WhenFull: fleet.FullWait})
	p.pollInterval = 5 * time.Millisecond
	p.waitLimit = 30 * time.Millisecond
	if _, err := p.Ready(t.Context(), "build1"); !errors.Is(err, errHostWaitLimit) || !errors.Is(err, fleet.ErrFull) {
		t.Fatalf("a host that stays full must end the wait with the limit and the cause, got %v", err)
	}
}

func TestPlacerWaitStopsWithItsContext(t *testing.T) {
	p := placerWithSession(t, fleet.Host{AllProjects: true, Name: "build1", SSH: "me@build1", Workspace: "/srv/work", Bin: "/srv/bin/herrscher", MaxSessions: 1, WhenFull: fleet.FullWait})
	p.pollInterval = 5 * time.Millisecond
	p.waitLimit = time.Minute
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Millisecond)
	defer cancel()
	if _, err := p.Ready(ctx, "build1"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("a cancelled create must stop waiting, got %v", err)
	}
}

func TestPlacerRefusesAProjectOffTheHostList(t *testing.T) {
	p := placerWith(t, fleet.Host{Name: "build1", SSH: "me@build1", Workspace: "/srv/work", Bin: "/srv/bin/herrscher", Projects: []string{"app"}}, "")
	if err := p.EnsureProject(t.Context(), "build1", "other", "/srv/work/other"); !errors.Is(err, errProjectNotAllowed) {
		t.Fatalf("a project missing from the host list must be refused before any clone, got %v", err)
	}
}

func TestCheckProjectFollowsTheListOrTheAllFlag(t *testing.T) {
	if err := checkProject(fleet.Host{AllProjects: true}, "anything"); err != nil {
		t.Fatalf("a host recorded for all projects refused one: %v", err)
	}
	if err := checkProject(fleet.Host{Projects: []string{"app"}}, "other"); !errors.Is(err, errProjectNotAllowed) {
		t.Fatalf("a project outside the list = %v, want errProjectNotAllowed", err)
	}
	if err := checkProject(fleet.Host{Projects: []string{"app"}}, ""); !errors.Is(err, errProjectMissing) {
		t.Fatalf("no project on a host with a list = %v, want errProjectMissing", err)
	}
}

func TestPlacerRefusesAnUnpinnedHost(t *testing.T) {
	p := placerWithLayout(t, fleet.Host{AllProjects: true, Name: "build1", SSH: "me@build1", Workspace: "/srv/work", Bin: "/srv/bin/herrscher"}, "", testRuntime(t))
	if _, err := p.Ready(t.Context(), "build1"); !errors.Is(err, fleet.ErrKeyPinMissing) {
		t.Fatalf("a host without a pinned key must be refused with ErrKeyPinMissing, got %v", err)
	}
}
