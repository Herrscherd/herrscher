package sessionforgetest

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/checkout"
	"github.com/Herrscherd/herrscher/core/internal/prwatch"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	// Session is the session State records.
	Session = "alpha"

	exchangeLimit = 10 * time.Second
)

// State returns a state that records Session, which works in dir and speaks language.
func State(tb testing.TB, dir, language string) *state.State {
	tb.Helper()
	return StateWith(tb, &state.Session{Dir: dir, Language: language})
}

// StateWith returns a state that records session as Session.
func StateWith(tb testing.TB, session *state.Session) *state.State {
	tb.Helper()
	recorded := *session
	recorded.Person = authz.LocalPersonID
	recorded.Name = Session
	recorded.ChannelID = "chan-" + Session
	store, err := state.LoadState(filepath.Join(tb.TempDir(), "state.json"))
	if err != nil {
		tb.Fatal(err)
	}
	if err := store.AddSessionInSlot(recorded, nil); err != nil {
		tb.Fatal(err)
	}
	return store
}

// AddSession records in store an open session of dir that follows the open pull request number.
func AddSession(tb testing.TB, store *state.State, name, dir string, number int) {
	tb.Helper()
	session := state.Session{Person: authz.LocalPersonID, Name: name, ChannelID: "chan-" + name, Dir: dir, PullRequest: number, PullRequestState: contracts.PullRequestOpen}
	if err := store.AddSessionInSlot(session, nil); err != nil {
		tb.Fatal(err)
	}
}

// Needs returns what a desk works with over store when the forge is client: every repository is allowed with
// the same token, nobody listens to the announcements, and a session that names no language speaks English.
func Needs(store *state.State, client contracts.Forge) sessionforge.Needs {
	return sessionforge.Needs{
		Messages:     clitext.NewMessages(),
		Language:     func(name string) i18n.Language { return languageOf(store, name) },
		Store:        store,
		Credentials:  allowEveryRepository,
		Open:         Opener(client),
		Git:          checkout.Git,
		Clock:        prwatch.SystemClock(),
		Limit:        exchangeLimit,
		AccountLimit: exchangeLimit,
		SpawnLimit:   exchangeLimit,
		Announcer:    silence{},
		Delegate:     refuseDelegation,
	}
}

func allowEveryRepository(context.Context, contracts.ForgeRepoRef, contracts.Effect) (contracts.ForgeCredentials, error) {
	return testCredentials{}, nil
}

func languageOf(store *state.State, name string) i18n.Language {
	session, ok := store.FindSession(name)
	if !ok {
		return i18n.English
	}
	language, err := i18n.ParseLanguage(session.Language)
	if err != nil {
		return i18n.English
	}
	return language
}

type testCredentials struct{}

func (testCredentials) Token(context.Context, contracts.ForgeHost) (contracts.ForgeToken, error) {
	return contracts.NewForgeToken("test-token", "", contracts.TokenSourceSaved)
}

func (testCredentials) Invalidate(context.Context, contracts.ForgeHost) {}

func refuseDelegation(context.Context, contracts.DelegateRequest, func(string) error) (string, error) {
	return "", sessionforge.ErrNoCoordinator
}

type silence struct{}

func (silence) Ready() bool { return true }

func (silence) Announce(string, contracts.Notice) {}
