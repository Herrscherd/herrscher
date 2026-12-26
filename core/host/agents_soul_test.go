package host

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	soulAgentName = "banyan"
	oldSoul       = "OLD"
	newSoul       = "NEW"
)

func TestASoulChangedWhileASessionRunsMakesItAppearUntilItRelaunches(t *testing.T) {
	root := t.TempDir()
	agents := agent.NewStore(root)
	if _, err := agents.Create(agent.CreateSpec{Name: soulAgentName, Soul: oldSoul, Backend: soulAgentName}); err != nil {
		t.Fatal(err)
	}
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	sessions := []state.Session{
		{Name: "beta", Agent: soulAgentName, SoulFingerprint: agent.SoulFingerprint(oldSoul)},
		{Name: "alpha", Agent: soulAgentName, Title: "Première", SoulFingerprint: agent.SoulFingerprint(oldSoul)},
		{Name: "gamma", Agent: soulAgentName},
		{Name: "delta", Agent: soulAgentName, Archived: true, SoulFingerprint: agent.SoulFingerprint(oldSoul)},
	}
	for index := range sessions {
		if err := st.AddSessionInSlot(sessions[index], nil); err != nil {
			t.Fatal(err)
		}
	}
	host := agentHost{store: st}
	roster := agent.NewRoster(agent.RosterNeeds{Store: agents, SoulSessionsOf: host.soulSessionsOf})

	if got := soulNames(t, roster); len(got) != 0 {
		t.Fatalf("sessions on the current soul are listed: %v", got)
	}
	if err := os.WriteFile(filepath.Join(root, soulAgentName, "SOUL.md"), []byte(newSoul), 0o600); err != nil {
		t.Fatal(err)
	}
	stale, err := roster.SoulSessions(context.Background(), soulAgentName)
	if err != nil {
		t.Fatal(err)
	}
	want := []agent.SoulSession{{Name: "alpha", Title: "Première"}, {Name: "beta", Title: "beta"}}
	if !slices.Equal(stale, want) {
		t.Fatalf("stale sessions = %+v, want %+v", stale, want)
	}
	if _, err := st.SetSoulFingerprint("alpha", agent.SoulFingerprint(newSoul)); err != nil {
		t.Fatal(err)
	}
	if got := soulNames(t, roster); !slices.Equal(got, []string{"beta"}) {
		t.Fatalf("after alpha relaunched, stale = %v, want beta alone", got)
	}
}

func TestASessionSeesNoStaleSessionOutsideItsOwnTree(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	for _, name := range []string{"caller", "stranger"} {
		if err := st.AddSessionInSlot(state.Session{Name: name, Agent: soulAgentName, SoulFingerprint: agent.SoulFingerprint(oldSoul)}, nil); err != nil {
			t.Fatal(err)
		}
	}
	stale := agentHost{store: st}.soulSessionsOf(sessionContext("caller")(), soulAgentName, agent.SoulFingerprint(newSoul))
	if want := []agent.SoulSession{{Name: "caller", Title: "caller"}}; !slices.Equal(stale, want) {
		t.Fatalf("stale sessions = %+v, want %+v", stale, want)
	}
}

func soulNames(t *testing.T, roster *agent.Roster) []string {
	t.Helper()
	stale, err := roster.SoulSessions(context.Background(), soulAgentName)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(stale))
	for _, sess := range stale {
		names = append(names, sess.Name)
	}
	return names
}
