package sessionforge_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	otherRepoURL   = "https://forge.example.test/acme/other.git"
	brokenRepoURL  = "https://forge.example.test/acme/broken.git"
	stalledRepoURL = "https://forge.example.test/acme/stalled.git"
	stallCap       = 5 * time.Second
	tightLimit     = 20 * time.Millisecond
	ampleLimit     = time.Second
)

type account struct {
	name       string
	login      string
	unreadable bool
	stalls     bool
}

func (account) Token(context.Context, contracts.ForgeHost) (contracts.ForgeToken, error) {
	return contracts.NewForgeToken("test-token", "", contracts.TokenSourceSaved)
}

func (account) Invalidate(context.Context, contracts.ForgeHost) {}

type accountForge struct {
	contracts.Forge

	account account
}

func (f accountForge) Connection(ctx context.Context) (contracts.ForgeConnection, error) {
	switch {
	case f.account.stalls:
		return stalledConnection(ctx)
	case f.account.unreadable:
		return contracts.ForgeConnection{}, errors.New("token revoked")
	}
	return contracts.ForgeConnection{Login: f.account.login}, nil
}

func stalledConnection(ctx context.Context) (contracts.ForgeConnection, error) {
	select {
	case <-ctx.Done():
		return contracts.ForgeConnection{}, ctx.Err()
	case <-time.After(stallCap):
		return contracts.ForgeConnection{Login: "stalled-login"}, nil
	}
}

func (f accountForge) ReviewThreads(ctx context.Context, _ contracts.PullRequestRef, _ contracts.PageRequest) (contracts.Page[contracts.ReviewThread], error) {
	if err := ctx.Err(); err != nil {
		return contracts.Page[contracts.ReviewThread]{}, err
	}
	return contracts.Page[contracts.ReviewThread]{Items: []contracts.ReviewThread{{ID: "thread-1"}}}, nil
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

type repo struct {
	session string
	name    string
	origin  string
	author  string
	account account
}

func standardRepos() []repo {
	return []repo{
		{session: "work", name: "widget", author: "alice", account: account{login: "alice-work"}},
		{session: "home", name: "other", origin: otherRepoURL, author: "alice", account: account{login: "alice"}},
		{session: "home-two", name: "other", origin: otherRepoURL, author: "ana", account: account{login: "alice"}},
		{session: "broken", name: "broken", origin: brokenRepoURL, author: "alice", account: account{unreadable: true}},
	}
}

func deskOverRepos(t *testing.T, limit time.Duration, repos []repo) (*sessionforge.Desk, *accountsOfHost) {
	t.Helper()
	sessionforgetest.RegisterForgeHost(t)
	store, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	accounts := &accountsOfHost{byRepo: make(map[string]account), opened: make(map[string]int)}
	for index, spec := range repos {
		dir := sessionforgetest.EmptyClone(t)
		if spec.origin != "" {
			sessionforgetest.Git(t, dir, "remote", "set-url", "origin", spec.origin)
		}
		held := spec.account
		held.name = spec.name
		accounts.byRepo[spec.name] = held
		session := state.Session{Person: authz.LocalPersonID, Name: spec.session, ChannelID: "chan-" + spec.session, Dir: dir, PullRequest: index + 1, PullRequestState: contracts.PullRequestOpen, PullRequestAuthor: spec.author}
		if err := store.AddSessionInSlot(session, nil); err != nil {
			t.Fatal(err)
		}
	}
	needs := sessionforgetest.Needs(store, nil)
	needs.Credentials = accounts.credentials
	needs.Open = accounts.open
	needs.AccountLimit = limit
	return sessionforge.NewDesk(needs), accounts
}

func everyVisible(string) bool {
	return true
}

func TestInboxReadsTheConnectedAccountOfEachRepository(t *testing.T) {
	desk, accounts := deskOverRepos(t, ampleLimit, standardRepos())
	rows := desk.Inbox(t.Context(), everyVisible)

	wantMine := map[string]*bool{"work": boolOf(false), "home": boolOf(true), "home-two": boolOf(false), "broken": nil}
	if len(rows) != len(wantMine) {
		t.Fatalf("inbox rows = %d, want %d", len(rows), len(wantMine))
	}
	for _, row := range rows {
		assertMine(t, row.Session.Name, row.Mine, wantMine[row.Session.Name])
	}
	for _, name := range []string{"widget", "other", "broken"} {
		if accounts.opened[name] != 1 {
			t.Fatalf("forge opened %d times for %s, want once per repository within one command", accounts.opened[name], name)
		}
	}
}

func TestAnUnreadableAccountLeavesMineAbsentAndTheCommandSucceeds(t *testing.T) {
	desk, _ := deskOverRepos(t, ampleLimit, standardRepos())
	for _, row := range desk.Inbox(t.Context(), everyVisible) {
		if row.Session.Name == "broken" && row.Mine != nil {
			t.Fatalf("mine of the unreadable account = %v, want absent", *row.Mine)
		}
	}
	broken, err := desk.Threads(t.Context(), "broken")
	if err != nil {
		t.Fatalf("threads with an unreadable account = %v, want success", err)
	}
	if broken.Viewer != "" {
		t.Fatalf("viewer of an unreadable account = %q, want empty", broken.Viewer)
	}
	readable, err := desk.Threads(t.Context(), "home")
	if err != nil {
		t.Fatal(err)
	}
	if readable.Viewer != "alice" {
		t.Fatalf("viewer of the other repository = %q, want alice", readable.Viewer)
	}
}

func TestAStalledAccountReadDoesNotDelayTheInboxNorTheOtherRepositories(t *testing.T) {
	desk, accounts := deskOverRepos(t, tightLimit, []repo{
		{session: "stuck", name: "stalled", origin: stalledRepoURL, author: "alice", account: account{login: "alice", stalls: true}},
		{session: "home", name: "other", origin: otherRepoURL, author: "alice", account: account{login: "alice"}},
	})
	rows := desk.Inbox(t.Context(), everyVisible)

	if len(rows) != 2 {
		t.Fatalf("inbox rows = %d, want 2 even though an account stalls", len(rows))
	}
	if rows[0].Session.Name != "home" || rows[1].Session.Name != "stuck" {
		t.Fatalf("rows order = %q, %q, want home then stuck", rows[0].Session.Name, rows[1].Session.Name)
	}
	for _, row := range rows {
		assertMine(t, row.Session.Name, row.Mine, nil)
	}
	if accounts.opened["other"] != 0 {
		t.Fatalf("forge opened %d times for the repository after the bound, want 0", accounts.opened["other"])
	}
}

func TestAStalledAccountDoesNotDelayTheThreads(t *testing.T) {
	desk, _ := deskOverRepos(t, tightLimit, []repo{
		{session: "stuck", name: "stalled", origin: stalledRepoURL, author: "alice", account: account{login: "alice", stalls: true}},
	})
	ctx, cancel := context.WithTimeout(t.Context(), ampleLimit)
	defer cancel()
	threads, err := desk.Threads(ctx, "stuck")
	if err != nil {
		t.Fatalf("threads with a stalled account = %v, want success", err)
	}
	if threads.Viewer != "" {
		t.Fatalf("viewer of a stalled account = %q, want empty", threads.Viewer)
	}
	if len(threads.Items) != 1 {
		t.Fatalf("threads = %d, want 1", len(threads.Items))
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
