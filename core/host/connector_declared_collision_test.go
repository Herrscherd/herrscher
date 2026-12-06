//go:build !windows

package host

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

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

	done := rig.callAsync(t.Context(), t, "drive", "add", "box", "--kind", connectorstest.KindPlain, "--agents", "read")
	rig.allowOnly(t, "drive add box --kind plain --agents read")
	call := <-done
	if call.err == nil {
		t.Fatal("a plain add over a declared connection succeeded, want a refusal")
	}
	if !strings.Contains(call.err.Error(), "already exists") {
		t.Fatalf("the refusal is %q, want the existing-connection refusal", call.err)
	}
	if _, err := rig.catalog.Find("box"); err == nil {
		t.Fatal("the catalogue holds box after the refused add, want no instance")
	}
	assertDeclaredOwnedBy(t, rig.store, "drive:box", "sam")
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
	assertDeclaredOwnedBy(t, rig.store, "drive:box", "sam")
}

func assertDeclaredOwnedBy(t *testing.T, store *state.State, id, owner string) {
	t.Helper()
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
	assertDeclaredOwnedBy(t, rig.store, "drive:box", "sam")
}
