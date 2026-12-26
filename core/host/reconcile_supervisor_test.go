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
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

func TestReconcileStopsTheBridgeOfARemovedSession(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	st := state.NewState(t.TempDir() + "/s.json")
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	h := newHub(st, sup, nil, t.TempDir(), cli.NewRegistry(clitext.NewMessages()), nil, approvalTab, sessionTab, config.PluginWritesAllow)
	h.runtime = isolatedRuntimeDir(t)
	t.Cleanup(h.stopLive)

	sess := state.Session{Person: authz.LocalPersonID, Name: "orphan", ChannelID: "c1", Type: "text"}
	if err := st.AddSessionInSlot(sess, nil); err != nil {
		t.Fatal(err)
	}
	sup.Start(sessionstore.Supervised(sess))
	h.reconcile(t.Context())
	if !sup.Running("orphan") {
		t.Fatal("a persisted session must keep its bridge")
	}

	if _, err := st.RemoveSession("orphan"); err != nil {
		t.Fatal(err)
	}
	h.reconcile(t.Context())
	if sup.Running("orphan") {
		t.Fatal("a removed session must not leave a supervised bridge behind")
	}
}

func TestReconcileStopsTheBridgeOfAnArchivedSession(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	st := state.NewState(t.TempDir() + "/s.json")
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	h := newHub(st, sup, nil, t.TempDir(), cli.NewRegistry(clitext.NewMessages()), nil, approvalTab, sessionTab, config.PluginWritesAllow)
	h.runtime = isolatedRuntimeDir(t)
	t.Cleanup(h.stopLive)

	sess := state.Session{Person: authz.LocalPersonID, Name: "shelved", ChannelID: "c1", Type: "text"}
	if err := st.AddSessionInSlot(sess, nil); err != nil {
		t.Fatal(err)
	}
	sup.Start(sessionstore.Supervised(sess))
	h.reconcile(t.Context())

	obs.LogCleanup(st.SetArchived("shelved", true))
	h.reconcile(t.Context())
	if sup.Running("shelved") {
		t.Fatal("an archived session must not leave a supervised bridge behind")
	}
}
