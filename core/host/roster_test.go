package host

import (
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

func TestRosterProjectsAgents(t *testing.T) {
	root := t.TempDir()
	st := agent.NewStore(root)
	if _, err := st.Create(agent.CreateSpec{Name: "cedar", Backend: "cedar", Tags: []string{"refactor", "tests"}}); err != nil {
		t.Fatalf("seed agent: %v", err)
	}
	got := NewRoster(clitext.NewMessages(), root).Agents()
	if len(got) != 1 {
		t.Fatalf("want 1 agent, got %d (%+v)", len(got), got)
	}
	a := got[0]
	if a.Name != "cedar" || a.Backend != "cedar" || len(a.Tags) != 2 {
		t.Fatalf("bad projection: %+v", a)
	}
}

func TestRosterEmptyWhenNoRoot(t *testing.T) {
	got := NewRoster(clitext.NewMessages(), filepath.Join(t.TempDir(), "absent")).Agents()
	if len(got) != 0 {
		t.Fatalf("missing root must yield empty roster, got %+v", got)
	}
}
