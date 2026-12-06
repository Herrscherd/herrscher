package host

import (
	"context"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type fakeConnectorRemover struct {
	calls   int
	outcome connectors.RevocationOutcome
	err     error
}

func (f *fakeConnectorRemover) Remove(context.Context, string) (connectors.RevocationOutcome, error) {
	f.calls++
	return f.outcome, f.err
}

func connectorRemoveVerbs(st *state.State, remover connectorRemover) *connectorVerbs {
	return &connectorVerbs{
		family:   "github",
		remover:  remover,
		store:    st,
		hosts:    newHostMessages(),
		messages: clitext.NewMessages(),
		lang:     func() i18n.Language { return i18n.English },
	}
}

func removeInput(instance string) contracts.Input {
	return contracts.Input{Rest: []string{instance}}
}

func TestRemovingAConnectorRefusesWhileASessionUsesItsConnection(t *testing.T) {
	st := connectionTestState(t)
	if err := st.AddSession(state.Session{Name: "alpha", Vendor: "claude", Connection: "github:perso"}); err != nil {
		t.Fatal(err)
	}
	remover := &fakeConnectorRemover{}
	_, err := connectorRemoveVerbs(st, remover).remove(context.Background(), removeInput("perso"))
	if !errors.Is(err, state.ErrConnectionInUse) {
		t.Fatalf("remove gave %v, want ErrConnectionInUse", err)
	}
	if remover.calls != 0 {
		t.Fatalf("the service was called %d times; a refused remove must not reach it", remover.calls)
	}
}

func TestRemovingAnIdleConnectorCallsTheService(t *testing.T) {
	st := connectionTestState(t)
	remover := &fakeConnectorRemover{outcome: connectors.RevocationNotRequired}
	if _, err := connectorRemoveVerbs(st, remover).remove(context.Background(), removeInput("perso")); err != nil {
		t.Fatal(err)
	}
	if remover.calls != 1 {
		t.Fatalf("the service was called %d times, want once", remover.calls)
	}
}

func TestAFailedConnectorRemovalIsReported(t *testing.T) {
	st := connectionTestState(t)
	failure := errors.New("the catalog refused")
	_, err := connectorRemoveVerbs(st, &fakeConnectorRemover{err: failure}).remove(context.Background(), removeInput("perso"))
	if !errors.Is(err, failure) {
		t.Fatalf("remove gave %v, want the service failure", err)
	}
}
