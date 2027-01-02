package agent

import (
	"context"
	"errors"
	"slices"
	"testing"
)

type traceLog struct {
	steps []string
}

type fakeConnectorAccess struct {
	trace *traceLog
	fail  error
}

func (f *fakeConnectorAccess) RenameAgent(_ context.Context, name, newName string) error {
	f.trace.steps = append(f.trace.steps, "connectors "+name+"->"+newName)
	return f.fail
}

type traceStateNames struct {
	trace *traceLog
}

func (f *traceStateNames) RenameAgent(name, newName string) error {
	f.trace.steps = append(f.trace.steps, "state "+name+"->"+newName)
	return nil
}

func rosterWithNeeds(fixture renameFixture, edit func(*RosterNeeds)) *Roster {
	needs := RosterNeeds{
		Store:    fixture.store,
		Voices:   fixture.dir,
		Tokens:   fixture.vault,
		LiveBots: fixture.live,
		Gateways: func() []string { return []string{"chat"} },
	}
	edit(&needs)
	return NewRoster(needs)
}

func TestRenameGivesTheConnectorAccessAfterTheStateAndBeforeTheLiveBots(t *testing.T) {
	fixture := renameWith(t, nil, make(map[string]string))
	trace := &traceLog{}
	fixture.live.onCall = func() { trace.steps = append(trace.steps, "live") }
	roster := rosterWithNeeds(fixture, func(needs *RosterNeeds) {
		needs.Names = &traceStateNames{trace: trace}
		needs.Connectors = &fakeConnectorAccess{trace: trace}
	})

	if _, err := roster.Rename(context.Background(), "rin", "ren"); err != nil {
		t.Fatalf("rename: %v", err)
	}
	want := []string{"state rin->ren", "connectors rin->ren", "live"}
	if !slices.Equal(trace.steps, want) {
		t.Fatalf("steps = %v, want %v", trace.steps, want)
	}
}

func TestRenameRestoresTheStateAndTheHomeWhenAConnectorFails(t *testing.T) {
	key := BotTokenKey("chat", "rin")
	fixture := renameWith(t, []string{key + "=" + testSecret}, map[string]string{key: testSecret})
	trace := &traceLog{}
	failure := errors.New("catalogue locked")
	roster := rosterWithNeeds(fixture, func(needs *RosterNeeds) {
		needs.Names = &traceStateNames{trace: trace}
		needs.Connectors = &fakeConnectorAccess{trace: trace, fail: failure}
	})

	_, err := roster.Rename(context.Background(), "rin", "ren")
	if !errors.Is(err, failure) {
		t.Fatalf("err = %v, want the connector failure", err)
	}
	want := []string{"state rin->ren", "connectors rin->ren", "state ren->rin"}
	if !slices.Equal(trace.steps, want) {
		t.Fatalf("steps = %v, want %v", trace.steps, want)
	}
	if _, found := fixture.store.Get("rin"); !found {
		t.Fatal("the agent must be back under its old name")
	}
	if _, found := fixture.store.Get("ren"); found {
		t.Fatal("the new name must not be left behind")
	}
	if fixture.vault.values[key] != testSecret {
		t.Fatal("the vault must hold the token under its old key again")
	}
	if _, found := fixture.vault.values[BotTokenKey("chat", "ren")]; found {
		t.Fatal("the new key must leave the vault after the restore")
	}
}

func TestRenameReportsTheIssueTriggersThatNameTheOldAgent(t *testing.T) {
	fixture := renameWith(t, nil, make(map[string]string))
	roster := rosterWithNeeds(fixture, func(needs *RosterNeeds) {
		needs.IssueAgents = func() (map[string]string, error) {
			return map[string]string{"forge.example.test/o/c": "rin", "forge.example.test/o/a": "rin", "forge.example.test/o/b": "other"}, nil
		}
	})

	renamed, err := roster.Rename(context.Background(), "rin", "ren")
	if err != nil {
		t.Fatalf("rename: %v", err)
	}
	want := []string{"forge.example.test/o/a", "forge.example.test/o/c"}
	if !slices.Equal(renamed.Triggers, want) {
		t.Fatalf("triggers = %v, want %v", renamed.Triggers, want)
	}
}

func TestRenameSaysNothingAboutTriggersWhenTheConfigIsUnreadable(t *testing.T) {
	fixture := renameWith(t, nil, make(map[string]string))
	roster := rosterWithNeeds(fixture, func(needs *RosterNeeds) {
		needs.IssueAgents = func() (map[string]string, error) { return nil, errors.New("config unreadable") }
	})

	renamed, err := roster.Rename(context.Background(), "rin", "ren")
	if err != nil {
		t.Fatalf("rename must still succeed: %v", err)
	}
	if len(renamed.Triggers) != 0 {
		t.Fatalf("triggers = %v, want none when the config is unreadable", renamed.Triggers)
	}
}
