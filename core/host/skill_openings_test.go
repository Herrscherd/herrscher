package host

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/bridge"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/skillopening"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestAnOpeningIsKeptWithTheSessionAndTheProjectOfItsBridge(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	st := state.NewState(statePath)
	session := state.Session{Person: authz.LocalPersonID, Name: "lead", ChannelID: "c1", Agent: "builder", Project: "atlas", Dir: t.TempDir()}
	if err := st.AddSessionInSlot(session, nil); err != nil {
		t.Fatal(err)
	}
	opened := time.Now().UTC()
	sink := SkillOpeningsOf(statePath, "lead")
	if err := sink.Record(t.Context(), []bridge.SkillOpening{{Time: opened, Skill: "web", Version: 3, Agent: "builder", Turn: "t1"}}); err != nil {
		t.Fatal(err)
	}
	got, unreadable, err := SkillOpeningsReader(statePath)(opened.Add(-time.Hour), opened.Add(time.Hour))
	if err != nil || len(unreadable) != 0 {
		t.Fatalf("read back = %v, unreadable %v", err, unreadable)
	}
	want := skillopening.Opening{Time: opened, Skill: "web", Version: 3, Agent: "builder", Session: "lead", Project: "atlas", Turn: "t1"}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("openings = %+v, want %+v", got, want)
	}
}
