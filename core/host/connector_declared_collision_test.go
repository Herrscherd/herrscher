//go:build !windows

package host

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/connection/relay"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/connectionview"
	"github.com/Herrscherd/herrscher/core/operatorterminal"
)

func TestAPlainAddOverADeclaredConnectionIsRefusedBeforeTheCatalogAdds(t *testing.T) {
	fake := connectorstest.New(t, "alpha")
	rig := newConnectorRigOwnedBy(t, fake.Connector(), connectors.Instance{Name: "existing", Kind: connectorstest.KindLinked}, "sam")
	rig.fake = fake
	if err := rig.store.AddDeclaredConnection("alpha:box", "alpha", "sam", true, noComputedConnections); err != nil {
		t.Fatal(err)
	}
	fake.SetForgetBroken(true)

	done := rig.callAsync(t.Context(), t, "alpha", "add", "box", "--kind", connectorstest.KindPlain, "--agents", "read")
	rig.allowOnly(t, "alpha add box --kind plain --agents read")
	call := <-done
	if call.err == nil {
		t.Fatal("a plain add over a declared connection succeeded, want a refusal")
	}
	if !strings.Contains(call.err.Error(), "already exists") {
		t.Fatalf("the refusal is %q, want the existing-connection refusal", call.err)
	}
	if errors.Is(call.err, connectors.ErrRemoveAgain) {
		t.Fatalf("the refused add was written then rolled back (%v), want the refusal before any write", call.err)
	}
	if _, err := rig.catalog.Find("box"); err == nil {
		t.Fatal("the catalogue holds box after the refused add, want no instance")
	}
	assertDeclaredOwnedBy(t, rig.store)
}

func TestAnOAuthAddOverAConnectionDeclaredMeanwhileIsUndone(t *testing.T) {
	provider := newOAuthProvider(t)
	rig, tokens := newOAuthAddRigOwnedBy(t, provider, "sam")

	done := rig.callAsync(t.Context(), t, "alpha", "add", "box", "--kind", "oauth", "--agents", "read")
	rig.allowOnly(t, oauthAddSubject)
	awaitLinkNoted(t, rig.catalog.Dir())
	if err := rig.store.AddDeclaredConnection("alpha:box", "alpha", "sam", false, noComputedConnections); err != nil {
		t.Fatalf("declare alpha:box during the sign in: %v", err)
	}
	private, _ := rig.gateway.operatorPosts()
	browse(t, provider.server.Client(), provider.linkIn(private[0]))
	call := <-done
	if call.err == nil {
		t.Fatal("the oauth add over a connection declared meanwhile succeeded, want a refusal")
	}
	if _, err := rig.catalog.Find("box"); err == nil {
		t.Fatal("the catalogue still holds box: the add was not undone")
	}
	if tokens.count() != 0 {
		t.Fatalf("tokens of the undone add were kept: %d slot(s)", tokens.count())
	}
	assertDeclaredOwnedBy(t, rig.store)
}

func assertDeclaredOwnedBy(t *testing.T, store *state.State) {
	t.Helper()
	const id, owner = "alpha:box", "sam"
	for _, mark := range store.SnapshotConnectionMarks() {
		if mark.ID == id {
			if mark.Owner != owner || !mark.Declared {
				t.Fatalf("mark %s = %+v, want the declared owner %s", id, mark, owner)
			}
			return
		}
	}
	t.Fatalf("no mark for %s, want the declared one", id)
}

func noComputedConnections() (map[string]bool, error) { return make(map[string]bool), nil }

func TestTheTerminalAddRefusesAnIdentifierADeclaredConnectionHolds(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	store, err := state.LoadState(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.AddPerson(organisation.Person{ID: "sam"}); err != nil {
		t.Fatal(err)
	}
	if err = store.AddDeclaredConnection("alpha:box", "alpha", "sam", true, noComputedConnections); err != nil {
		t.Fatal(err)
	}
	fake := connectorstest.New(t, "alpha")
	box := connectorNameOf(t, "box")

	written := false
	err = operatorterminal.Connector(clitext.NewMessages(), statePath, fake.Connector()).Add(t.Context(), box, func(connectors.Commit) error {
		written = true
		return nil
	})
	if !errors.Is(err, connection.ErrExists) {
		t.Fatalf("a terminal add over a declared connection gave %v, want ErrConnectionExists", err)
	}
	if written {
		t.Fatal("the refused terminal add ran its write")
	}
	reloaded, err := state.ReadState(statePath)
	if err != nil {
		t.Fatal(err)
	}
	assertDeclaredOwnedBy(t, reloaded)
	for _, mark := range reloaded.SnapshotConnectionMarks() {
		if mark.ID == "alpha:box" && !mark.Default {
			t.Fatal("the refused terminal add took the default of sam, want it kept")
		}
	}

	other := connectorNameOf(t, "other")
	err = operatorterminal.Connector(clitext.NewMessages(), statePath, fake.Connector()).Add(t.Context(), other, func(connectors.Commit) error { return nil })
	if err != nil {
		t.Fatalf("a terminal add over a free identifier gave %v, want nil", err)
	}
}

func TestTheTerminalWriteHoldsTheConnectionLockAcrossRecheckAndWrite(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	if _, err := state.LoadState(statePath); err != nil {
		t.Fatal(err)
	}
	fake := connectorstest.New(t, "alpha")
	err := operatorterminal.Connector(clitext.NewMessages(), statePath, fake.Connector()).Add(t.Context(), connectorNameOf(t, "box"), func(commit connectors.Commit) error {
		return commit(func() error {
			ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
			defer cancel()
			unlock, lockErr := connectionview.LockIDs(ctx, statePath)
			if lockErr == nil {
				unlock()
				return errors.New("the connection lock was free during the terminal write: a declaration could land between the recheck and the write")
			}
			return nil
		})
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestADeclarationIsNotBlockedByAnOpenTerminalPrompt(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	store, err := state.LoadState(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.AddPerson(organisation.Person{ID: "sam"}); err != nil {
		t.Fatal(err)
	}
	catalog := connectionTestCatalog(t)
	catalog.families = func() []string { return []string{"alpha"} }
	catalog.partDir = filepath.Dir(statePath)
	fake := connectorstest.New(t, "alpha")
	connector := fake.Connector()
	box := connectorNameOf(t, "box")

	prompting := make(chan struct{})
	answered := make(chan struct{})
	terminal := make(chan error, 1)
	go func() {
		terminal <- operatorterminal.Connector(clitext.NewMessages(), statePath, connector).Add(t.Context(), box, func(commit connectors.Commit) error {
			close(prompting)
			<-answered
			return commit(func() error {
				return operatorterminal.ConnectorService(statePath, connector).Add(t.Context(), connectors.Instance{Name: "box", Kind: connectorstest.KindPlain}, nil)
			})
		})
	}()
	receive(t, prompting, "the terminal prompt to open")

	registry := connectionTestRegistry(t, store, catalog, &relay.Hub{}, nil)
	declaration := make(chan error, 1)
	go func() {
		addErr := runConnection(t.Context(), registry, "add", map[string]string{"owner": "sam"}, "alpha:box")
		declaration <- addErr
	}()
	declarationErr := receive(t, declaration, "the declaration while the terminal prompt is open")
	if declarationErr != nil {
		t.Fatalf("the declaration gave %v while a terminal prompt was open, want it to finish", declarationErr)
	}
	close(answered)
	terminalErr := receive(t, terminal, "the terminal add")
	if !errors.Is(terminalErr, connection.ErrExists) {
		t.Fatalf("the terminal write after the declaration gave %v, want ErrConnectionExists", terminalErr)
	}
}

func TestAConnectionAddAndATerminalWriteOfOneIdentifierAreSerialized(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	store, err := state.LoadState(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.AddPerson(organisation.Person{ID: "sam"}); err != nil {
		t.Fatal(err)
	}
	catalog := connectionTestCatalog(t)
	catalog.families = func() []string { return []string{"alpha"} }
	catalog.partDir = filepath.Dir(statePath)
	fake := connectorstest.New(t, "alpha")
	connector := fake.Connector()
	box := connectorNameOf(t, "box")

	entered := make(chan struct{})
	declared := make(chan struct{})
	overlapped := make(chan bool, 1)
	terminal := make(chan error, 1)
	go func() {
		terminal <- operatorterminal.Connector(clitext.NewMessages(), statePath, connector).Add(t.Context(), box, func(commit connectors.Commit) error {
			return commit(func() error {
				close(entered)
				select {
				case <-declared:
					overlapped <- true
				case <-time.After(300 * time.Millisecond):
					overlapped <- false
				}
				return operatorterminal.ConnectorService(statePath, connector).Add(t.Context(), connectors.Instance{Name: "box", Kind: connectorstest.KindPlain}, nil)
			})
		})
	}()
	receive(t, entered, "the terminal write reaching its write")

	registry := connectionTestRegistry(t, store, catalog, &relay.Hub{}, nil)
	declaration := make(chan error, 1)
	go func() {
		addErr := runConnection(t.Context(), registry, "add", map[string]string{"owner": "sam"}, "alpha:box")
		close(declared)
		declaration <- addErr
	}()

	if receive(t, overlapped, "the terminal write's window") {
		t.Fatal("the connection add completed while the terminal write held the identifier: the declaration was not serialized")
	}
	terminalErr := receive(t, terminal, "the terminal add")
	if terminalErr != nil {
		t.Fatalf("the terminal add gave %v, want it to write the first connection", terminalErr)
	}
	declarationErr := receive(t, declaration, "the connection add")
	if !errors.Is(declarationErr, connection.ErrExists) {
		t.Fatalf("the connection add after the terminal add gave %v, want ErrConnectionExists", declarationErr)
	}
}

func connectorNameOf(t *testing.T, name string) contracts.ConnectorName {
	t.Helper()
	parsed, err := contracts.ParseConnectorName(name)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func receive[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()
	select {
	case value := <-ch:
		return value
	case <-time.After(5 * time.Second):
		t.Fatalf("%s did not finish within 5s", what)
	}
	var zero T
	return zero
}

func TestAnOAuthAddOverADeclaredConnectionPostsNoSignInLink(t *testing.T) {
	provider := newOAuthProvider(t)
	rig, tokens := newOAuthAddRigOwnedBy(t, provider, "sam")
	if err := rig.store.AddDeclaredConnection("alpha:box", "alpha", "sam", false, noComputedConnections); err != nil {
		t.Fatal(err)
	}

	done := rig.callAsync(t.Context(), t, "alpha", "add", "box", "--kind", "oauth", "--agents", "read")
	rig.allowOnly(t, oauthAddSubject)
	call := <-done
	if call.err == nil || !strings.Contains(call.err.Error(), "already exists") {
		t.Fatalf("the oauth add over a declared connection returned %v, want the existing-connection refusal", call.err)
	}
	if private, _ := rig.gateway.operatorPosts(); len(private) != 0 {
		t.Fatalf("%d sign-in message(s) posted for a connection already declared, want none", len(private))
	}
	if tokens.count() != 0 {
		t.Fatalf("tokens were saved for a refused add: %d slot(s)", tokens.count())
	}
	assertDeclaredOwnedBy(t, rig.store)
}
