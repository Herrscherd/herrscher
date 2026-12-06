//go:build !windows

package host

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestAPlainAddOverADeclaredConnectionIsRefusedBeforeTheCatalogAdds(t *testing.T) {
	fake := connectorstest.New(t, "drive")
	rig := newConnectorRigOwnedBy(t, fake.Connector(), connectors.Instance{Name: "existing", Kind: connectorstest.KindLinked}, "sam")
	rig.fake = fake
	if err := rig.store.AddDeclaredConnection("drive:box", "drive", "sam", true, noComputedConnections); err != nil {
		t.Fatal(err)
	}
	fake.SetForgetBroken(true)

	done := rig.callAsync(t.Context(), t, "drive", "add", "box", "--kind", connectorstest.KindPlain, "--agents", "read")
	rig.allowOnly(t, "drive add box --kind plain --agents read")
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
	ledger := filepath.Join(rig.catalog.Dir(), connectors.OperatorPostsFile)

	done := rig.callAsync(t.Context(), t, "drive", "add", "box", "--kind", "oauth", "--agents", "read")
	rig.allowOnly(t, oauthAddSubject)
	waitFor(t, "the link to be noted with its message", func() bool {
		raw, err := os.ReadFile(ledger)
		return err == nil && strings.Contains(string(raw), "private-1")
	})
	if err := rig.store.AddDeclaredConnection("drive:box", "drive", "sam", false, noComputedConnections); err != nil {
		t.Fatalf("declare drive:box during the sign in: %v", err)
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
	if len(tokens.slots) != 0 {
		t.Fatalf("tokens of the undone add were kept: %d slot(s)", len(tokens.slots))
	}
	assertDeclaredOwnedBy(t, rig.store)
}

func assertDeclaredOwnedBy(t *testing.T, store *state.State) {
	t.Helper()
	const id, owner = "drive:box", "sam"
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
	if err = store.AddPerson(state.Person{ID: "sam"}); err != nil {
		t.Fatal(err)
	}
	if err = store.AddDeclaredConnection("drive:box", "drive", "sam", true, noComputedConnections); err != nil {
		t.Fatal(err)
	}
	fake := connectorstest.New(t, "drive")
	box, err := contracts.ParseConnectorName("box")
	if err != nil {
		t.Fatal(err)
	}

	written := false
	err = ConnectorTerminalAdd(t.Context(), NewMessages(), statePath, fake.Connector(), box, func() error {
		written = true
		return nil
	})
	if !errors.Is(err, state.ErrConnectionExists) {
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
		if mark.ID == "drive:box" && !mark.Default {
			t.Fatal("the refused terminal add took the default of sam, want it kept")
		}
	}

	other, err := contracts.ParseConnectorName("other")
	if err != nil {
		t.Fatal(err)
	}
	if err = ConnectorTerminalAdd(t.Context(), NewMessages(), statePath, fake.Connector(), other, func() error { return nil }); err != nil {
		t.Fatalf("a terminal add over a free identifier gave %v, want nil", err)
	}
}

func TestTheTerminalAddHoldsTheConnectionLockAcrossCheckAndWrite(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	if _, err := state.LoadState(statePath); err != nil {
		t.Fatal(err)
	}
	fake := connectorstest.New(t, "drive")
	err := ConnectorTerminalAdd(t.Context(), NewMessages(), statePath, fake.Connector(), connectorNameOf(t, "box"), func() error {
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()
		unlock, lockErr := lockConnectionIDs(ctx, statePath)
		if lockErr == nil {
			unlock()
			return errors.New("the connection lock was free during the terminal add: a declaration could land between the check and the write")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestAConnectionAddAndATerminalAddOfOneIdentifierAreSerialized(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	store, err := state.LoadState(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.AddPerson(state.Person{ID: "sam"}); err != nil {
		t.Fatal(err)
	}
	catalog := connectionTestCatalog(t, "")
	catalog.families = []string{"drive"}
	catalog.partDir = filepath.Dir(statePath)
	fake := connectorstest.New(t, "drive")
	connector := fake.Connector()
	box := connectorNameOf(t, "box")

	entered := make(chan struct{})
	declared := make(chan struct{})
	overlapped := make(chan bool, 1)
	terminal := make(chan error, 1)
	go func() {
		terminal <- ConnectorTerminalAdd(t.Context(), NewMessages(), statePath, connector, box, func() error {
			close(entered)
			select {
			case <-declared:
				overlapped <- true
			case <-time.After(300 * time.Millisecond):
				overlapped <- false
			}
			return ConnectorTerminalService(statePath, connector).Add(t.Context(), connectors.Instance{Name: "box", Kind: connectorstest.KindPlain}, nil)
		})
	}()
	receive(t, entered, "the terminal add reaching its write")

	declaration := make(chan error, 1)
	go func() {
		_, addErr := addConnection(t.Context(), newHostMessages(), clitext.NewMessages(), i18n.English, store, catalog, connectionInput(map[string]string{connRefParam: "drive:box", connOwnerParam: "sam"}))
		close(declared)
		declaration <- addErr
	}()

	if receive(t, overlapped, "the terminal add's window") {
		t.Fatal("the connection add completed while the terminal add held the identifier: the declaration was not serialized")
	}
	if err = receive(t, terminal, "the terminal add"); err != nil {
		t.Fatalf("the terminal add gave %v, want it to write the first connection", err)
	}
	if err = receive(t, declaration, "the connection add"); !errors.Is(err, state.ErrConnectionExists) {
		t.Fatalf("the connection add after the terminal add gave %v, want ErrConnectionExists", err)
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
	if err := rig.store.AddDeclaredConnection("drive:box", "drive", "sam", false, noComputedConnections); err != nil {
		t.Fatal(err)
	}

	done := rig.callAsync(t.Context(), t, "drive", "add", "box", "--kind", "oauth", "--agents", "read")
	rig.allowOnly(t, oauthAddSubject)
	call := <-done
	if call.err == nil || !strings.Contains(call.err.Error(), "already exists") {
		t.Fatalf("the oauth add over a declared connection returned %v, want the existing-connection refusal", call.err)
	}
	if private, _ := rig.gateway.operatorPosts(); len(private) != 0 {
		t.Fatalf("%d sign-in message(s) posted for a connection already declared, want none", len(private))
	}
	if len(tokens.slots) != 0 {
		t.Fatalf("tokens were saved for a refused add: %d slot(s)", len(tokens.slots))
	}
	assertDeclaredOwnedBy(t, rig.store)
}
