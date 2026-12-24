package connectorcmd

import (
	"context"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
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

func commandsRemovingBy(t *testing.T, lang i18n.Language, remover *fakeConnectorRemover) *Commands {
	t.Helper()
	needs := needsOf(t, lang, connectorstest.New(t, "testforge").Connector())
	needs.Retirement = connectors.NewRetirement(remover, connectors.NewReminders(), func(string) {})
	return commandsFrom(t, needs)
}

func removeInput(instance string) contracts.Input {
	return contracts.Input{Rest: []string{instance}}
}

func TestRemovingAnIdleConnectorCallsTheService(t *testing.T) {
	remover := &fakeConnectorRemover{outcome: connectors.RevocationNotRequired}
	if _, err := commandsRemovingBy(t, i18n.English, remover).remove(t.Context(), removeInput("perso")); err != nil {
		t.Fatal(err)
	}
	if remover.calls != 1 {
		t.Fatalf("the service was called %d times, want once", remover.calls)
	}
}

func TestAFailedConnectorRemovalIsReported(t *testing.T) {
	failure := errors.New("the catalog refused")
	_, err := commandsRemovingBy(t, i18n.English, &fakeConnectorRemover{err: failure}).remove(t.Context(), removeInput("perso"))
	if !errors.Is(err, failure) {
		t.Fatalf("remove gave %v, want the service failure", err)
	}
}

func TestARemoveThatStallsReadsInTheOperatorLanguageThroughTheVerb(t *testing.T) {
	cause := errors.New("disk full")
	stalled := errors.Join(connectors.ErrRemoveAgain, &connectors.ForgetStalledError{Name: "perso", Cause: cause})
	commands := commandsRemovingBy(t, i18n.French, &fakeConnectorRemover{err: stalled})
	_, err := commands.remove(t.Context(), removeInput("perso"))
	want := "le connecteur n'a pas fini de retirer cette instance : relancez remove pour finir : disk full"
	if err == nil || err.Error() != want {
		t.Fatalf("remove gave %v, want the French text %q", err, want)
	}
	if !errors.Is(err, cause) || !errors.Is(err, connectors.ErrRemoveAgain) {
		t.Fatalf("remove gave %v, want the cause and ErrRemoveAgain both reachable", err)
	}
}
