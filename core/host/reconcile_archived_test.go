package host

import (
	"context"
	"testing"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

func TestReconcileSkipsArchived(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	st := state.NewState(t.TempDir() + "/s.json")
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	h := newHub(st, sup, nil, t.TempDir(), cli.NewRegistry(clitext.NewMessages()), nil, approvalTab, sessionTab, config.PluginWritesAllow)
	h.runtime = isolatedRuntimeDir(t)
	t.Cleanup(h.stopLive)

	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "recon-live", ChannelID: "c1", Type: "text"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "recon-arch", ChannelID: "c2", Type: "text", Archived: true}, nil); err != nil {
		t.Fatal(err)
	}
	h.reconcile(t.Context())

	h.mu.Lock()
	_, liveUp := h.live["recon-live"]
	_, archUp := h.live["recon-arch"]
	h.mu.Unlock()
	if !liveUp {
		t.Fatalf("live session should be supervised")
	}
	if archUp {
		t.Fatalf("archived session must not be supervised")
	}
}

func TestReconcileReapsInPlaceArchived(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	st := state.NewState(t.TempDir() + "/s.json")
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	h := newHub(st, sup, nil, t.TempDir(), cli.NewRegistry(clitext.NewMessages()), nil, approvalTab, sessionTab, config.PluginWritesAllow)
	h.runtime = isolatedRuntimeDir(t)
	t.Cleanup(h.stopLive)

	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "s", ChannelID: "c1", Type: "text"}, nil); err != nil {
		t.Fatal(err)
	}
	h.reconcile(t.Context())
	h.mu.Lock()
	_, up := h.live["s"]
	h.mu.Unlock()
	if !up {
		t.Fatalf("session should be live before archiving")
	}

	obs.LogCleanup(st.SetArchived("s", true))
	h.reconcile(t.Context())
	h.mu.Lock()
	_, stillUp := h.live["s"]
	h.mu.Unlock()
	if stillUp {
		t.Fatalf("archived session must be reaped from the live set on reconcile")
	}
}
