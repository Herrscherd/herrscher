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
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func TestHubScrollbackAndResume(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	st := state.NewState(t.TempDir() + "/s.json")
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	partDir := t.TempDir()
	h := newHub(st, sup, nil, partDir, cli.NewRegistry(clitext.NewMessages()), nil, approvalTab, sessionTab, config.PluginWritesAllow, withInfos(testInfos(st, partDir)))
	h.runtime = isolatedRuntimeDir(t)
	t.Cleanup(h.stopLive)

	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "seam", ChannelID: "c", Type: "text", Archived: true, ResumeToken: "tok", Vendor: "banyan", Project: "alpha"}, nil); err != nil {
		t.Fatal(err)
	}
	p := transcripts.Path(partDir, "seam")
	obs.LogCleanup(transcripts.Append(discardLogger(), p, transcripts.Entry{Ts: "t1", Role: "user", Text: "hi"}))
	obs.LogCleanup(transcripts.Append(discardLogger(), p, transcripts.Entry{Ts: "t2", Role: "assistant", Text: "yo"}))

	lines := h.Scrollback("seam")
	if len(lines) != 2 || lines[0].Role != "user" || lines[1].Text != "yo" {
		t.Fatalf("scrollback wrong: %+v", lines)
	}

	infos := h.Sessions()
	if len(infos) != 1 {
		t.Fatalf("want 1 session, got %d", len(infos))
	}
	si := infos[0]
	if !si.Archived || !si.Resumable || si.Backend != "banyan" || si.Project != "alpha" || si.LastTs != "t2" {
		t.Fatalf("SessionInfo not enriched: %+v", si)
	}

	if err := h.Resume("seam"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { obs.LogCleanup(sup.Stop("seam")) })
	got, _ := st.FindSession("seam")
	if got.Archived {
		t.Fatalf("resume should unarchive")
	}
	h.mu.Lock()
	_, up := h.live["seam"]
	h.mu.Unlock()
	if !up {
		t.Fatalf("resume should bring the session live")
	}

	if err := h.Resume("nope"); err == nil {
		t.Fatalf("resume of unknown session should error")
	}
}
