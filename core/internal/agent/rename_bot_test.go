package agent

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

type fakeTokenVault struct {
	values       map[string]string
	exchanges    int
	failExchange bool
	onExchange   func()
}

func (f *fakeTokenVault) Keys(context.Context) ([]string, error) {
	keys := make([]string, 0, len(f.values))
	for key := range f.values {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys, nil
}

func (f *fakeTokenVault) Values(_ context.Context, keys []string) (map[string]string, error) {
	held := make(map[string]string)
	for _, key := range keys {
		if value, found := f.values[key]; found {
			held[key] = value
		}
	}
	return held, nil
}

func (f *fakeTokenVault) Exchange(_ context.Context, moves []KeyMove) error {
	f.exchanges++
	if f.onExchange != nil {
		f.onExchange()
	}
	if f.failExchange {
		return errors.New("vault locked")
	}
	for _, move := range moves {
		delete(f.values, move.From)
		f.values[move.To] = move.Value
	}
	return nil
}

type fakeLiveBots struct {
	unsynced []string
	calls    []string
	onCall   func()
}

func (f *fakeLiveBots) RenameLive(_ context.Context, name, newName string) []string {
	f.calls = append(f.calls, name+"->"+newName)
	if f.onCall != nil {
		f.onCall()
	}
	return f.unsynced
}

type renameFixture struct {
	store   *Store
	dir     *Directory
	vault   *fakeTokenVault
	live    *fakeLiveBots
	roster  *Roster
	storeAt string
}

func renameWith(t *testing.T, environ []string, vaultValues map[string]string) renameFixture {
	t.Helper()
	store, dir, _, _ := directoryWith(t, environ)
	if _, err := store.Create(CreateSpec{Name: "rin"}); err != nil {
		t.Fatalf("create rin: %v", err)
	}
	vault := &fakeTokenVault{values: vaultValues}
	live := &fakeLiveBots{}
	roster := NewRoster(RosterNeeds{
		Store:    store,
		Voices:   dir,
		Tokens:   vault,
		LiveBots: live,
		Gateways: func() []string { return []string{"chat"} },
	})
	return renameFixture{store: store, dir: dir, vault: vault, live: live, roster: roster, storeAt: store.root}
}

func TestRenameMovesBotTokenToVaultAndDirectory(t *testing.T) {
	key := BotTokenKey("chat", "rin")
	fixture := renameWith(t, []string{key + "=" + testSecret}, map[string]string{key: testSecret})

	renamed, err := fixture.roster.Rename(context.Background(), "rin", "ren")
	if err != nil {
		t.Fatalf("rename: %v", err)
	}
	if _, found := fixture.store.Get("ren"); !found {
		t.Fatal("ren must exist after the rename")
	}
	if got := fixture.vault.values[BotTokenKey("chat", "ren")]; got != testSecret {
		t.Fatalf("vault under the new key = %q, want the moved token", got)
	}
	if _, left := fixture.vault.values[key]; left {
		t.Fatal("the old key must leave the vault")
	}
	if token := fixture.dir.TokenOf("chat", "ren"); token.Secret() != testSecret {
		t.Fatal("the directory must hold the token under the new name")
	}
	if fixture.dir.HasToken("chat", "rin") {
		t.Fatal("the old name must hold no token")
	}
	if len(renamed.Unsynced) != 0 {
		t.Fatalf("unsynced = %v, want none", renamed.Unsynced)
	}
}

func TestRenameReadsTheDirectoryBeforeRenamingLiveBots(t *testing.T) {
	key := BotTokenKey("chat", "rin")
	fixture := renameWith(t, []string{key + "=" + testSecret}, map[string]string{key: testSecret})
	listedBeforeBots := false
	fixture.live.onCall = func() {
		_, listedBeforeBots = fixture.store.Get("ren")
	}

	if _, err := fixture.roster.Rename(context.Background(), "rin", "ren"); err != nil {
		t.Fatalf("rename: %v", err)
	}
	if !listedBeforeBots {
		t.Fatal("the live bot must be renamed once the directory lists the new name")
	}
	if !slices.Equal(fixture.live.calls, []string{"rin->ren"}) {
		t.Fatalf("live calls = %v, want one rin->ren", fixture.live.calls)
	}
}

func TestRenameRefusesTokenNotSyncedWithTheVault(t *testing.T) {
	key := BotTokenKey("chat", "rin")
	fixture := renameWith(t, []string{key + "=" + testSecret}, make(map[string]string))

	_, err := fixture.roster.Rename(context.Background(), "rin", "ren")
	var keyErr *BotKeyError
	if !errors.As(err, &keyErr) || !errors.Is(err, ErrBotKeyUnsynced) || keyErr.Key != key {
		t.Fatalf("err = %v, want an unsynced refusal on %s", err, key)
	}
	if fixture.exchangesMade() != 0 {
		t.Fatal("a refused rename must write nothing to the vault")
	}
	if _, found := fixture.store.Get("rin"); !found {
		t.Fatal("a refused rename must keep the agent under its name")
	}
}

func TestRenameRefusesTokenSharedWithAnotherAgent(t *testing.T) {
	key := BotTokenKey("chat", "my-agent")
	fixture := renameWith(t, nil, map[string]string{key: testSecret})
	if _, err := fixture.store.Create(CreateSpec{Name: "my_agent"}); err != nil {
		t.Fatalf("create my_agent: %v", err)
	}
	if _, err := fixture.store.Create(CreateSpec{Name: "my-agent"}); err != nil {
		t.Fatalf("create my-agent: %v", err)
	}

	_, err := fixture.roster.Rename(context.Background(), "my-agent", "other")
	if !errors.Is(err, ErrBotKeyShared) {
		t.Fatalf("err = %v, want a shared refusal", err)
	}
	if fixture.exchangesMade() != 0 {
		t.Fatal("a refused rename must write nothing to the vault")
	}
}

func TestRenameRefusesTargetKeyAlreadyTaken(t *testing.T) {
	from, to := BotTokenKey("chat", "rin"), BotTokenKey("chat", "ren")
	fixture := renameWith(t, nil, map[string]string{from: testSecret, to: "other-secret"})

	_, err := fixture.roster.Rename(context.Background(), "rin", "ren")
	if !errors.Is(err, ErrBotKeyTaken) {
		t.Fatalf("err = %v, want a taken refusal", err)
	}
	if fixture.vault.values[to] != "other-secret" || fixture.exchangesMade() != 0 {
		t.Fatal("a refused rename must leave the target key untouched")
	}
}

func TestRenameRefusesANameWhoseKeyAnotherAgentWouldShare(t *testing.T) {
	fixture := renameWith(t, nil, map[string]string{BotTokenKey("chat", "rin"): testSecret})
	if _, err := fixture.store.Create(CreateSpec{Name: "my-agent"}); err != nil {
		t.Fatalf("create my-agent: %v", err)
	}

	_, err := fixture.roster.Rename(context.Background(), "rin", "my_agent")
	var refused *BotKeyError
	if !errors.As(err, &refused) || !errors.Is(err, ErrBotKeyShared) || refused.Key != BotTokenKey("chat", "my_agent") {
		t.Fatalf("err = %v, want a shared refusal on the new key", err)
	}
	if _, found := fixture.store.Get("rin"); !found || fixture.exchangesMade() != 0 {
		t.Fatal("a refused rename must change nothing")
	}
}

func TestRenameKeepsTheOldNameWhenADefaultCannotFollow(t *testing.T) {
	key := BotTokenKey("chat", "rin")
	fixture := renameWith(t, nil, map[string]string{key: testSecret})
	if err := os.Mkdir(filepath.Join(fixture.storeAt, defaultReviewerFile), 0o700); err != nil {
		t.Fatalf("block the default reviewer: %v", err)
	}

	if _, err := fixture.roster.Rename(context.Background(), "rin", "ren"); err == nil {
		t.Fatal("rename must fail when a default cannot be read")
	}
	if _, found := fixture.store.Get("rin"); !found {
		t.Fatal("the agent must be back under its old name")
	}
	if fixture.vault.values[key] != testSecret {
		t.Fatal("the vault must hold the token under its old key again")
	}
}

func TestRenameRestoresTheVaultWhenTheDirectoryCannotRename(t *testing.T) {
	key := BotTokenKey("chat", "rin")
	fixture := renameWith(t, []string{key + "=" + testSecret}, map[string]string{key: testSecret})
	fixture.vault.onExchange = func() {
		if fixture.exchangesMade() == 1 {
			lockDirectory(t, fixture.storeAt)
		}
	}

	_, err := fixture.roster.Rename(context.Background(), "rin", "ren")
	if err == nil {
		t.Fatal("rename must fail when the directory cannot be renamed")
	}
	if fixture.vault.values[key] != testSecret {
		t.Fatal("the vault must hold the token under its old key again")
	}
	if _, found := fixture.vault.values[BotTokenKey("chat", "ren")]; found {
		t.Fatal("the new key must leave the vault after the restore")
	}
	if fixture.exchangesMade() != 2 {
		t.Fatalf("exchanges = %d, want the move then the restore", fixture.exchangesMade())
	}
	if len(fixture.live.calls) != 0 {
		t.Fatal("no live bot may be renamed when the directory fails")
	}
}

func TestRenameReportsLiveBotsThatCouldNotFollow(t *testing.T) {
	key := BotTokenKey("chat", "rin")
	fixture := renameWith(t, []string{key + "=" + testSecret}, map[string]string{key: testSecret})
	fixture.live.unsynced = []string{"chat"}

	renamed, err := fixture.roster.Rename(context.Background(), "rin", "ren")
	if err != nil {
		t.Fatalf("rename: %v", err)
	}
	if !slices.Equal(renamed.Unsynced, []string{"chat"}) {
		t.Fatalf("unsynced = %v, want chat", renamed.Unsynced)
	}
}

func TestRenameWithoutBotKeepsThePlainRename(t *testing.T) {
	fixture := renameWith(t, nil, make(map[string]string))

	if _, err := fixture.roster.Rename(context.Background(), "rin", "ren"); err != nil {
		t.Fatalf("rename: %v", err)
	}
	if fixture.exchangesMade() != 0 {
		t.Fatal("an agent without a bot must not touch the vault")
	}
	if _, found := fixture.store.Get("ren"); !found {
		t.Fatal("the agent must carry its new name")
	}
}

func TestDeleteStillRefusesAnAgentWithABot(t *testing.T) {
	key := BotTokenKey("chat", "rin")
	fixture := renameWith(t, []string{key + "=" + testSecret}, map[string]string{key: testSecret})

	_, err := fixture.roster.Delete("rin")
	var held *HasBotError
	if !errors.As(err, &held) {
		t.Fatalf("err = %v, want a refusal because of the bot", err)
	}
}

func (f renameFixture) exchangesMade() int {
	return f.vault.exchanges
}

func lockDirectory(t *testing.T, root string) {
	t.Helper()
	if err := os.Chmod(root, 0o500); err != nil {
		t.Fatalf("lock directory: %v", err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(root, 0o700); err != nil {
			t.Errorf("unlock directory: %v", err)
		}
	})
}
