package agent

import (
	"context"
	"errors"
	"slices"
	"testing"
)

type fakeAgentNames struct {
	err    error
	calls  []string
	onCall func()
}

func (f *fakeAgentNames) RenameAgent(name, newName string) error {
	f.calls = append(f.calls, name+"->"+newName)
	if f.onCall != nil {
		f.onCall()
	}
	return f.err
}

func renameWithNames(t *testing.T, names *fakeAgentNames) renameFixture {
	t.Helper()
	key := BotTokenKey("chat", "rin")
	fixture := renameWith(t, []string{key + "=" + testSecret}, map[string]string{key: testSecret})
	fixture.roster = NewRoster(RosterNeeds{
		Store:    fixture.store,
		Voices:   fixture.dir,
		Tokens:   fixture.vault,
		LiveBots: fixture.live,
		Names:    names,
		Gateways: func() []string { return []string{"chat"} },
	})
	return fixture
}

func TestRenameAsksTheStateToFollowTheNewName(t *testing.T) {
	names := &fakeAgentNames{}
	fixture := renameWithNames(t, names)
	listedBeforeState := false
	names.onCall = func() {
		_, listedBeforeState = fixture.store.Get("ren")
	}

	if _, err := fixture.roster.Rename(context.Background(), "rin", "ren"); err != nil {
		t.Fatalf("rename: %v", err)
	}
	if !slices.Equal(names.calls, []string{"rin->ren"}) {
		t.Fatalf("state calls = %v, want one rin->ren", names.calls)
	}
	if !listedBeforeState {
		t.Fatal("the state must be renamed once the home carries the new name")
	}
	if !slices.Equal(fixture.live.calls, []string{"rin->ren"}) {
		t.Fatalf("live calls = %v, want one rin->ren after the state", fixture.live.calls)
	}
}

func TestRenameRestoresHomeAndVaultWhenTheStateCannotRename(t *testing.T) {
	names := &fakeAgentNames{err: errors.New("state locked")}
	fixture := renameWithNames(t, names)

	_, err := fixture.roster.Rename(context.Background(), "rin", "ren")
	if err == nil {
		t.Fatal("rename must fail when the state cannot be renamed")
	}
	if _, found := fixture.store.Get("rin"); !found {
		t.Fatal("the agent must carry its old name again")
	}
	if _, found := fixture.store.Get("ren"); found {
		t.Fatal("the new name must not exist after the restore")
	}
	if fixture.vault.values[BotTokenKey("chat", "rin")] != testSecret {
		t.Fatal("the vault must hold the token under its old key again")
	}
	if len(fixture.live.calls) != 0 {
		t.Fatal("no live bot may be renamed when the state fails")
	}
	if fixture.dir.HasToken("chat", "ren") {
		t.Fatal("the directory must not hold the token under the new name")
	}
}
