package sessionforge_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const otherRepoURL = "https://forge.example.test/acme/other.git"

type account struct {
	name       string
	login      string
	unreadable bool
}

func (account) Token(context.Context, contracts.ForgeHost) (contracts.ForgeToken, error) {
	return contracts.NewForgeToken("test-token", "", contracts.TokenSourceSaved)
}

func (account) Invalidate(context.Context, contracts.ForgeHost) {}

type accountForge struct {
	contracts.Forge

	account account
}

func (f accountForge) Connection(context.Context) (contracts.ForgeConnection, error) {
	if f.account.unreadable {
		return contracts.ForgeConnection{}, errors.New("token revoked")
	}
	return contracts.ForgeConnection{Login: f.account.login}, nil
}

func (accountForge) ReviewThreads(context.Context, contracts.PullRequestRef, contracts.PageRequest) (contracts.Page[contracts.ReviewThread], error) {
	return contracts.Page[contracts.ReviewThread]{}, nil
}

type accountsOfHost struct {
	byRepo map[string]account
	opened map[string]int
}

func (a *accountsOfHost) credentials(_ context.Context, repo contracts.ForgeRepoRef, _ contracts.Effect) (contracts.ForgeCredentials, error) {
	return a.byRepo[repo.Name()], nil
}

func (a *accountsOfHost) open(_ context.Context, _ contracts.ForgeHost, credentials contracts.ForgeCredentials) (contracts.Forge, error) {
	held, ok := credentials.(account)
	if !ok {
		return nil, errors.New("credentials of another kind")
	}
	a.opened[held.name]++
	return accountForge{account: held}, nil
}

func twoAccountsOnOneHost(t *testing.T) (*sessionforge.Desk, *accountsOfHost) {
	t.Helper()
	sessionforgetest.RegisterForgeHost(t)
	accounts := &accountsOfHost{
		byRepo: map[string]account{
			"widget": {name: "widget", login: "shan-work"},
			"other":  {name: "other", login: "shan"},
			"broken": {name: "broken", unreadable: true},
		},
		opened: make(map[string]int),
	}
	store, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	addPullRequest(t, store, "work", sessionforgetest.EmptyClone(t), 1, "shan")
	otherDir := sessionforgetest.EmptyClone(t)
	sessionforgetest.Git(t, otherDir, "remote", "set-url", "origin", otherRepoURL)
	addPullRequest(t, store, "home", otherDir, 2, "shan")
	addPullRequest(t, store, "home-two", otherDir, 3, "ana")
	brokenDir := sessionforgetest.EmptyClone(t)
	sessionforgetest.Git(t, brokenDir, "remote", "set-url", "origin", "https://forge.example.test/acme/broken.git")
	addPullRequest(t, store, "broken", brokenDir, 4, "shan")

	needs := sessionforgetest.Needs(store, nil)
	needs.Credentials = accounts.credentials
	needs.Open = accounts.open
	return sessionforge.NewDesk(needs), accounts
}

func addPullRequest(t *testing.T, store *state.State, name, dir string, number int, author string) {
	t.Helper()
	session := state.Session{Person: authz.LocalPersonID, Name: name, ChannelID: "chan-" + name, Dir: dir, PullRequest: number, PullRequestState: contracts.PullRequestOpen, PullRequestAuthor: author}
	if err := store.AddSessionInSlot(session, nil); err != nil {
		t.Fatal(err)
	}
}

func TestInboxReadsTheConnectedAccountOfEachRepository(t *testing.T) {
	desk, accounts := twoAccountsOnOneHost(t)
	rows := desk.Inbox(t.Context(), func(string) bool { return true })

	wantMine := map[string]*bool{"work": boolOf(false), "home": boolOf(true), "home-two": boolOf(false), "broken": nil}
	for _, row := range rows {
		assertMine(t, row.Session.Name, row.Mine, wantMine[row.Session.Name])
	}
	if len(rows) != len(wantMine) {
		t.Fatalf("inbox rows = %d, want %d", len(rows), len(wantMine))
	}
	for _, repo := range []string{"widget", "other", "broken"} {
		if accounts.opened[repo] != 1 {
			t.Fatalf("forge opened %d times for %s, want once per repository within one command", accounts.opened[repo], repo)
		}
	}
}

func TestAnUnreadableAccountLeavesMineAbsentAndTheCommandSucceeds(t *testing.T) {
	desk, _ := twoAccountsOnOneHost(t)
	rows := desk.Inbox(t.Context(), func(string) bool { return true })
	for _, row := range rows {
		if row.Session.Name == "broken" && row.Mine != nil {
			t.Fatalf("mine of the unreadable account = %v, want absent", *row.Mine)
		}
	}
	threads, err := desk.Threads(t.Context(), "broken")
	if err != nil {
		t.Fatalf("threads with an unreadable account = %v, want success", err)
	}
	if threads.Viewer != "" {
		t.Fatalf("viewer of an unreadable account = %q, want empty", threads.Viewer)
	}
	readable, err := desk.Threads(t.Context(), "home")
	if err != nil {
		t.Fatal(err)
	}
	if readable.Viewer != "shan" {
		t.Fatalf("viewer of the other repository = %q, want shan", readable.Viewer)
	}
}

func assertMine(t *testing.T, name string, got, want *bool) {
	t.Helper()
	switch {
	case want == nil && got != nil:
		t.Fatalf("%s: mine = %v, want absent", name, *got)
	case want != nil && (got == nil || *got != *want):
		t.Fatalf("%s: mine = %v, want %v", name, got, *want)
	}
}

func boolOf(value bool) *bool {
	return &value
}
