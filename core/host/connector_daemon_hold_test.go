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
	"github.com/Herrscherd/herrscher/core/connectors/connectorcmd"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/operatorpost"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestADaemonSignInHoldsItsNameSoATerminalAddOfItIsRefused(t *testing.T) {
	partDir := t.TempDir()
	statePath := filepath.Join(partDir, "state.json")
	store, err := state.LoadState(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "session"}, nil); err != nil {
		t.Fatal(err)
	}
	fake := connectorstest.New(t, "alpha")
	notices := &noticeSlot{}
	notices.bindOperator(operatorChannel{
		reaches: func(string) bool { return true },
		post: func(context.Context, string, contracts.Notice, *operatorpost.Ledger) (func(context.Context) bool, bool, error) {
			return func(context.Context) bool { return true }, true, nil
		},
		tell: func(context.Context, string, contracts.Notice) {},
	})
	family := openConnectorFamily(t, testLanguage(), store, partDir, notices, fake.Connector())
	held, release := fake.Hold()
	t.Cleanup(release)
	instance := connectors.Instance{Name: "box", Kind: connectorstest.KindLinked}
	daemon := make(chan error, 1)
	ctx := authz.WithPrincipal(t.Context(), authz.SessionPrincipal("session"))
	form := contracts.Input{Args: map[string]string{paramName: "box", connectorcmd.ParamKind: connectorstest.KindLinked}}
	go func() {
		_, addErr := family.run(ctx, verbAdd, form)
		daemon <- addErr
	}()
	select {
	case <-held:
	case early := <-daemon:
		t.Fatalf("the daemon sign in ended before its hold: %v", early)
	case <-time.After(10 * time.Second):
		t.Fatal("the daemon sign in did not reach its hold")
	}

	name, err := contracts.ParseConnectorName("box")
	if err != nil {
		t.Fatal(err)
	}
	service := ConnectorTerminalService(statePath, fake.Connector())
	err = ConnectorTerminal(clitext.NewMessages(), statePath, fake.Connector()).Add(t.Context(), name, func(commit connectors.Commit) error {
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
