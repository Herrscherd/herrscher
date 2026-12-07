package host

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestADaemonSignInHoldsItsNameSoATerminalAddOfItIsRefused(t *testing.T) {
	partDir := t.TempDir()
	statePath := filepath.Join(partDir, "state.json")
	if _, err := state.LoadState(statePath); err != nil {
		t.Fatal(err)
	}
	fake := connectorstest.New(t, "drive")
	notices := &noticeSlot{}
	notices.bindOperator(operatorChannel{
		reaches: func(string) bool { return true },
		post: func(context.Context, string, string, map[string]any, *operatorPostLedger) (func(context.Context) bool, bool, error) {
			return func(context.Context) bool { return true }, true, nil
		},
		tell: func(context.Context, string, string, map[string]any) {},
	})
	verbs := newConnectorVerbs(newHostMessages(), clitext.NewMessages(), testLanguage(), nil, partDir, notices, fake.Connector())
	held, release := fake.Hold()
	t.Cleanup(release)
	instance := connectors.Instance{Name: "box", Kind: connectorstest.KindTyped, Settings: map[string]string{"username": "alice"}}
	daemon := make(chan error, 1)
	go func() { daemon <- verbs.runSignIn(t.Context(), "session", instance) }()
	select {
	case <-held:
	case <-time.After(10 * time.Second):
		t.Fatal("the daemon sign in did not reach its hold")
	}

	name, err := contracts.ParseConnectorName("box")
	if err != nil {
		t.Fatal(err)
	}
	service := ConnectorTerminalService(statePath, fake.Connector())
	err = ConnectorTerminalAdd(t.Context(), NewMessages(), statePath, fake.Connector(), name, func(commit ConnectorTerminalWrite) error {
		return commit(func() error { return service.Add(t.Context(), instance, nil) })
	})
	if !errors.Is(err, connectors.ErrSignInNameBusy) {
		t.Fatalf("a terminal add of a name the daemon sign in holds = %v, want ErrSignInNameBusy", err)
	}

	release()
	select {
	case signInErr := <-daemon:
		if signInErr != nil {
			t.Fatalf("the daemon sign in: %v", signInErr)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the daemon sign in did not end after its hold was released")
	}
}
