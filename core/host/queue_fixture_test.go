package host

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/commandregistry"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/mention"
	"github.com/Herrscherd/herrscher/core/internal/session/queuecmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func inputFrame(text string) backlog.Item {
	return backlog.Item{Event: contracts.Event{T: eventwire.EventInput, Who: "leo", Text: text}}
}

func mustPush(t *testing.T, waiting *backlog.Backlog, item backlog.Item) {
	t.Helper()
	if err := waiting.Submit(t.Context(), item); err != nil {
		t.Fatalf("push on a queue with room: %v", err)
	}
}

func mustTake(t *testing.T, waiting *backlog.Backlog) backlog.Item {
	t.Helper()
	got, ok := waiting.Next()
	if !ok {
		t.Fatal("take found the queue empty")
	}
	return got
}

func runQueue(ctx context.Context, t *testing.T, sessions *sessionTable, args ...string) (string, error) {
	t.Helper()
	return runRoutedQueue(ctx, t, sessions, nil, args...)
}

func runRoutedQueue(ctx context.Context, t *testing.T, sessions *sessionTable, mentions mention.Resolver, args ...string) (string, error) {
	t.Helper()
	store := languageStore(t, state.Session{Person: authz.LocalPersonID, Name: "api"}, state.Session{Person: authz.LocalPersonID, Name: "lead"})
	family, err := queuecmd.Family(queueNeeds(clitext.NewMessages(), fixedLanguage(i18n.English), store, sessions, mentions))
	if err != nil {
		t.Fatal(err)
	}
	reg := commandregistry.New(clitext.NewMessages())
	if err := reg.MountNative(family); err != nil {
		t.Fatal(err)
	}
	return dispatchText(ctx, reg, append([]string{"queue"}, args...))
}
