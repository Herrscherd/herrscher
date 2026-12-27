package host

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
)

func TestArchivingThroughDispatchRevokesTheSessionsTokens(t *testing.T) {
	dispatchRevokesTheDoomedSession(t, "archive", func(st *state.State) error {
		return st.SetArchived("doomed", true)
	})
}

func TestClosingThroughDispatchRevokesTheSessionsTokens(t *testing.T) {
	dispatchRevokesTheDoomedSession(t, "close", func(st *state.State) error {
		_, err := st.RemoveSession("doomed")
		return err
	})
}

func dispatchRevokesTheDoomedSession(t *testing.T, verb string, remove func(*state.State) error) {
	t.Helper()
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	for _, name := range []string{"doomed", "kept"} {
		if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: name, ChannelID: "c-" + name, Incarnation: name}, nil); err != nil {
			t.Fatal(err)
		}
	}
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	doomedToken := sessionTab.tokens.Issue("doomed")
	keptToken := sessionTab.tokens.Issue("kept")
	seedCtx, endSeed := context.WithCancel(t.Context())
	t.Cleanup(endSeed)
	doomedSeedToken := sessionTab.tokens.Lend(seedCtx, "doomed", sessionstore.Open(st))
	keptSeedToken := sessionTab.tokens.Lend(seedCtx, "kept", sessionstore.Open(st))

	reg := cli.NewRegistry(clitext.NewMessages())
	command := contracts.Leaf(mustName(t, verb), contracts.EffectWrite, func(context.Context, contracts.Input) (contracts.Result, error) {
		return contracts.Result{}, remove(st)
	}).Help(clitext.CmdParamHealthDeep)
	mountTestFamily(t, reg, "session", command)
	h := newHub(st, nil, nil, t.TempDir(), reg, nil, testApprovals(t), sessionTab, config.PluginWritesAllow)
	h.runtime = isolatedRuntimeDir(t)
	h.startBridge = func(state.Session, time.Duration) error { return nil }
	h.stopBridge = func(string) error { return nil }
	t.Cleanup(h.stopLive)

	if !sessionTab.tokens.Matches("doomed", doomedToken) {
		t.Fatal("the session token is refused before the session is removed, the check below would prove nothing")
	}
	if !sessionTab.tokens.Matches("doomed", doomedSeedToken) {
		t.Fatal("the seed token is refused before the session is removed, the check below would prove nothing")
	}
	if _, err := h.Dispatch(WithLocalOperator(t.Context()), []string{"session", verb}); err != nil {
		t.Fatalf("session %s: %v", verb, err)
	}

	if sessionTab.tokens.Matches("doomed", doomedToken) {
		t.Fatalf("session %s left the token of the session answering approvals", verb)
	}
	if sessionTab.tokens.Matches("doomed", doomedSeedToken) {
		t.Fatalf("session %s left a live one-shot seed token answering approvals", verb)
	}
	if !sessionTab.tokens.Matches("kept", keptToken) {
		t.Fatalf("session %s revoked the token of a session still present", verb)
	}
	if !sessionTab.tokens.Matches("kept", keptSeedToken) {
		t.Fatalf("session %s revoked the seed token of a session still present", verb)
	}
}
