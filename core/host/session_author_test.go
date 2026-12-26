package host

import (
	"context"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestHandoffNamesItsSourceWhoeverCallsIt(t *testing.T) {
	callers := map[string]context.Context{
		"the operator":    WithLocalOperator(t.Context()),
		"another session": authz.WithPrincipal(t.Context(), authz.SessionPrincipal("gamma")),
	}
	for who, ctx := range callers {
		rec := &handoffRecord{}
		if _, err := runHandoff(ctx, fakeHandoff(rec, fixedClock(), "alpha"), map[string]string{paramName: "alpha", paramTo: "beta"}); err != nil {
			t.Fatalf("%s: %v", who, err)
		}
		if rec.sentFrom != "alpha" {
			t.Fatalf("called by %s, the handoff is sent from %q, want alpha", who, rec.sentFrom)
		}
	}
}

func TestASeedNamesTheSessionThatRunsIt(t *testing.T) {
	for name, test := range map[string]struct {
		as   func(ctx context.Context) context.Context
		want string
	}{
		"a session": {func(ctx context.Context) context.Context {
			return authz.WithPrincipal(ctx, authz.SessionPrincipal("lead"))
		}, "lead"},
		"the operator": {WithLocalOperator, ""},
	} {
		t.Run(name, func(t *testing.T) {
			var published []contracts.Event
			runtime := oneShotSeedRuntime{
				asked: seedDesk(t), persists: newPersistWrites(), messages: clitext.NewMessages(),
				backend: func(context.Context, state.Session) (contracts.Backend, error) { return plainSeedBackend{}, nil },
				publish: func(_ string, event contracts.Event) { published = append(published, event) },
			}
			sess := state.Session{Person: authz.LocalPersonID, Name: "s1", ChannelID: "channel"}
			if _, err := runOneShotSeedWithIDRuntime(test.as(t.Context()), sess, "task", "turn-1", nil, runtime); err != nil {
				t.Fatal(err)
			}
			index := slices.IndexFunc(published, func(event contracts.Event) bool { return event.T == eventwire.EventHuman })
			if index < 0 || published[index].From != test.want {
				t.Fatalf("published %+v, want the task from %q", published, test.want)
			}
		})
	}
}
