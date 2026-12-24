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
		reminders: connectors.NewReminders(),
		family:    "testforge",
		remover:   remover,
		store:     st,
		hosts:     clitext.NewMessages(),
		lang:      func() i18n.Language { return i18n.English },
	}
}

func removeInput(instance string) contracts.Input {
	return contracts.Input{Rest: []string{instance}}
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

func TestARemoveThatStallsReadsInTheOperatorLanguageThroughTheVerb(t *testing.T) {
	st := connectionTestState(t)
	cause := errors.New("disk full")
	stalled := errors.Join(connectors.ErrRemoveAgain, &connectors.ForgetStalledError{Name: "perso", Cause: cause})
	verbs := connectorRemoveVerbs(st, &fakeConnectorRemover{err: stalled})
	verbs.lang = fixedLanguage(i18n.French)
	_, err := verbs.remove(context.Background(), removeInput("perso"))
	want := "le connecteur n'a pas fini de retirer cette instance : relancez remove pour finir : disk full"
	if err == nil || err.Error() != want {
		t.Fatalf("remove gave %v, want the French text %q", err, want)
	}
	if !errors.Is(err, cause) || !errors.Is(err, connectors.ErrRemoveAgain) {
		t.Fatalf("remove gave %v, want the cause and ErrRemoveAgain both reachable", err)
	}
}
