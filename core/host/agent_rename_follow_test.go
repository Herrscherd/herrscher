package host

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/schedule"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type openedSessions struct{ specs []gateway.CreateSession }

func (o *openedSessions) Create(_ context.Context, spec gateway.CreateSession) (contracts.Result, error) {
	o.specs = append(o.specs, spec)
	return contracts.Result{}, nil
}

func TestAgentRenameIsFollowedByLiveSessionsAndSchedules(t *testing.T) {
	useVaultState(t)
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := store.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "alpha", Agent: "rin"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := store.PutSchedule(schedule.Schedule{Name: "daily", Task: "report", Agent: "rin"}); err != nil {
		t.Fatal(err)
	}
	agents := agent.NewStore(t.TempDir())
	if _, err := agents.Create(agent.CreateSpec{Name: "rin", Soul: "soul"}); err != nil {
		t.Fatal(err)
	}
	messages := clitext.NewMessages()
	table := newSessionTable(tableNeeds{messages: messages, store: store})
	driver := testDriver(driverNeeds{name: "alpha", agent: "rin"})
	table.register(driver)
	registry := cli.NewRegistry(messages)
	voices := agent.NewDirectory(agents, nil, slog.New(slog.DiscardHandler), nil)
	if err := mountAgents(context.Background(), registry, agentHost{messages: messages, lang: fixedLanguageSource(i18n.English), warnings: io.Discard, store: store, agents: agents, voices: voices}); err != nil {
		t.Fatal(err)
	}

	if _, err := registry.Dispatch(WithLocalOperator(context.Background()), []string{"agent", "rename", "--name=rin", "--new-name=ren"}); err != nil {
		t.Fatalf("rename: %v", err)
	}

	driver.Signature.Open("turn")
	if got := driver.Signature.Sign(contracts.Event{}).Agent; got != "ren" {
		t.Errorf("live session signs as %q, want ren", got)
	}
	opened := &openedSessions{}
	if err := (scheduleSessions{creator: opened}).Open(context.Background(), "daily-run", store.Schedules[0]); err != nil {
		t.Fatal(err)
	}
	if opened.specs[0].Agent != "ren" {
		t.Errorf("schedule opens a session for %q, want ren", opened.specs[0].Agent)
	}
	saved, err := state.LoadState(store.Path())
	if err != nil {
		t.Fatal(err)
	}
	if session, _ := saved.FindSession("alpha"); session.Agent != "ren" {
		t.Errorf("saved session runs %q, want ren", session.Agent)
	}
}
