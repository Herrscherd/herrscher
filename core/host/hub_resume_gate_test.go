package host

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

var (
	errResumeProject   = errors.New("project refused by host")
	errResumeReady     = errors.New("ready called for a refused project")
	errResumeWaitedOut = errors.New("resume waited out a stopped hub")
)

type resumeHosts struct {
	manager.Hosts

	allowed string
	ready   bool
}

func (f *resumeHosts) CheckProject(_, project string) error {
	if project != f.allowed {
		return errResumeProject
	}
	return nil
}

func (f *resumeHosts) Ready(context.Context, string) (*state.HostSlot, error) {
	f.ready = true
	return nil, errResumeReady
}

func (f *resumeHosts) CheckAccount(context.Context, string, string, string) error { return nil }

func (f *resumeHosts) ReadyForSession(ctx context.Context, name, _, _ string) (*state.HostSlot, error) {
	return f.Ready(ctx, name)
}

type stallHosts struct {
	manager.Hosts
}

func (stallHosts) CheckProject(string, string) error { return nil }

func (stallHosts) Ready(ctx context.Context, _ string) (*state.HostSlot, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(2 * time.Second):
		return nil, errResumeWaitedOut
	}
}

func (s stallHosts) CheckAccount(context.Context, string, string, string) error { return nil }

func (s stallHosts) ReadyForSession(ctx context.Context, name, _, _ string) (*state.HostSlot, error) {
	return s.Ready(ctx, name)
}

func TestHubResumeRefusesAProjectOffTheListBeforeReady(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "api", Host: "box", Project: "api", Archived: true}, nil); err != nil {
		t.Fatal(err)
	}
	h := newHub(st, nil, nil, t.TempDir(), nil, nil, newApprovalTableWithNoMountedLeaf(io.Discard), newSessionTable(clitext.NewMessages(), nil, nil), config.PluginWritesAllow)
	hosts := &resumeHosts{allowed: "app"}
	h.hosts = hosts
	if err := h.Resume("api"); !errors.Is(err, errResumeProject) {
		t.Fatalf("a resume of a session whose project the host no longer takes must be refused, got %v", err)
	}
	if hosts.ready {
		t.Fatal("a refused project must be refused before the resume waits for a place")
	}
	if sess, _ := st.FindSession("api"); !sess.Archived {
		t.Fatal("a refused resume must leave the session archived")
	}
}

func TestHubResumeWaitingForARoomEndsWhenTheHubStops(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "parked", Host: "box", Archived: true}, nil); err != nil {
		t.Fatal(err)
	}
	lifetime, stop := context.WithCancel(t.Context())
	h := newHub(st, nil, nil, t.TempDir(), nil, nil, newApprovalTableWithNoMountedLeaf(io.Discard), newSessionTable(clitext.NewMessages(), nil, nil), config.PluginWritesAllow, withLifetime(lifetime))
	h.hosts = stallHosts{}
	stop()
	if err := h.Resume("parked"); !errors.Is(err, context.Canceled) {
		t.Fatalf("a resume waiting for a place must end when the hub stops, got %v", err)
	}
}
