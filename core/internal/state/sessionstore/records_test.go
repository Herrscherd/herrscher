package sessionstore_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
	"github.com/Herrscherd/herrscher/core/internal/worktreerules"
)

func TestOnlyALocalWorktreeOfAProjectThatAsksForItRetiresAfterTheMerge(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddProject(projects.Project{Name: "app", Repos: []string{"app"}}); err != nil {
		t.Fatal(err)
	}
	update := worktreerules.Update{AfterMerge: new(worktreerules.AfterMergeDelete)}
	if err := st.SetProjectWorktreeRules("app", update, authz.PersonActor(authz.LocalPersonID), time.Now()); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		session state.Session
		retires bool
	}{
		{session: state.Session{Name: "worktree", Project: "app", Worktree: "/work/app"}, retires: true},
		{session: state.Session{Name: "elsewhere", Project: "app", Worktree: "/work/app", Host: "forge"}},
		{session: state.Session{Name: "shared", Project: "app", Dir: "/work/app"}},
		{session: state.Session{Name: "scratch", Project: "app", Worktree: "/work/app", Scratch: true}},
		{session: state.Session{Name: "keeping", Project: "site", Worktree: "/work/site"}},
	}
	for idx := range cases {
		session := cases[idx].session
		session.ChannelID = "chan-" + session.Name
		if err := st.AddSessionInSlot(session, nil); err != nil {
			t.Fatal(err)
		}
	}
	records := sessionstore.Records{Store: st}
	for idx := range cases {
		if got := records.RetiresAfterMerge(cases[idx].session.Name); got != cases[idx].retires {
			t.Errorf("session %s retires = %v, want %v", cases[idx].session.Name, got, cases[idx].retires)
		}
	}
	if records.RetiresAfterMerge("unknown") {
		t.Error("a session nobody opened retires its branches")
	}
}
