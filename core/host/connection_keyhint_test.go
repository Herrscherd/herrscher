package host

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/vault"
)

const (
	keyHintSecret       = "sk-ant-api03-Qw3rTyUiOpAsDfGhJkLzXcVbNm-middle-segment-4f2a"
	keyHintConnection   = "testbackend:key-1"
	keyHintWant         = `"keyHint":"sk-ant…4f2a"`
	keyHintOwnerSession = "ana-session"
	keyHintLocalSession = "local-session"
)

func keyHintFixture(t *testing.T, owner string) tokenFixture {
	t.Helper()
	fx := isolateTokenTest(t)
	for _, person := range []string{"ana", "bob"} {
		if err := fx.store.AddPerson(state.Person{ID: person, Name: person, Identities: []string{person}}); err != nil {
			t.Fatal(err)
		}
	}
	live := fx.catalog.liveness(newHostMessages())
	if err := fx.store.AddDeclaredConnection(keyHintConnection, backendfixture.Kind, owner, false, live); err != nil {
		t.Fatal(err)
	}
	sessions := []state.Session{
		{Name: keyHintOwnerSession, Person: "ana"},
		{Name: keyHintLocalSession, Person: state.LocalPersonID},
	}
	for idx := range sessions {
		if err := fx.store.AddSessionInSlot(sessions[idx], nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := fx.tokens.store(t.Context(), keyHintConnection, keyHintSecret); err != nil {
		t.Fatal(err)
	}
	return fx
}

func listKeyHintJSON(ctx context.Context, fx tokenFixture) (string, error) {
	return listConnectionsRendered(ctx, newHostMessages(), clitext.NewMessages(), fx.store, fx.catalog, true)
}

func TestConnectionListJSONCarriesAKeyHintNotTheKey(t *testing.T) {
	fx := keyHintFixture(t, state.LocalPersonID)
	out, err := listKeyHintJSON(WithLocalOperator(t.Context()), fx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, keyHintWant) {
		t.Fatalf("connection list --json = %s, want %s", out, keyHintWant)
	}
	for _, leaked := range []string{keyHintSecret, "Qw3rTyUiOp", "middle-segment"} {
		if strings.Contains(out, leaked) {
			t.Fatalf("connection list --json leaks %q: %s", leaked, out)
		}
	}
}

func TestKeyHintIsShownOnlyToTheOwnerOrTheOperator(t *testing.T) {
	tests := []struct {
		name  string
		owner string
		ctx   func() context.Context
		want  bool
	}{
		{name: "the operator sees the hint of any owner", owner: "ana", ctx: operatorKeyHintCtx, want: true},
		{name: "the owner sees the hint of her connection", owner: "ana", ctx: principalKeyHintCtx("ana"), want: true},
		{name: "another person gets no hint", owner: "ana", ctx: principalKeyHintCtx("bob"), want: false},
		{name: "the local owner's connection is hidden from a linked person", owner: state.LocalPersonID, ctx: principalKeyHintCtx("bob"), want: false},
		{name: "a caller without a principal gets no hint", owner: state.LocalPersonID, ctx: context.Background, want: false},
		{name: "a session acting for the owner gets no hint", owner: "ana", ctx: sessionKeyHintCtx(keyHintOwnerSession), want: false},
		{name: "a session of the local person gets no hint on a local connection", owner: state.LocalPersonID, ctx: sessionKeyHintCtx(keyHintLocalSession), want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx := keyHintFixture(t, tt.owner)
			out, err := listKeyHintJSON(tt.ctx(), fx)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Contains(out, keyHintWant); got != tt.want {
				t.Fatalf("connection list --json shows the hint = %t, want %t: %s", got, tt.want, out)
			}
			if strings.Contains(out, keyHintSecret) {
				t.Fatalf("connection list --json leaks the key: %s", out)
			}
		})
	}
}

func operatorKeyHintCtx() context.Context {
	return WithLocalOperator(context.Background())
}

func principalKeyHintCtx(id string) func() context.Context {
	return func() context.Context {
		return context.WithValue(context.Background(), corePrincipalKey{}, authz.Principal{ID: id})
	}
}

func sessionKeyHintCtx(session string) func() context.Context {
	return func() context.Context {
		return context.WithValue(context.Background(), corePrincipalKey{}, authz.SessionPrincipal(session))
	}
}

func TestKeyHintStaysHiddenFromAnUnlinkedCallerWhenTheOwnerIsEmpty(t *testing.T) {
	fx := keyHintFixture(t, state.LocalPersonID)
	for idx := range fx.store.ConnectionMarks {
		if fx.store.ConnectionMarks[idx].ID == keyHintConnection {
			fx.store.ConnectionMarks[idx].Owner = ""
		}
	}
	out, err := listKeyHintJSON(principalKeyHintCtx("unlinked")(), fx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"id":"`+keyHintConnection+`"`) {
		t.Fatalf("connection list --json = %s, want the connection listed", out)
	}
	if strings.Contains(out, keyHintWant) || strings.Contains(out, keyHintSecret) {
		t.Fatalf("connection list --json shows the hint of an empty owner to an unlinked caller: %s", out)
	}
	shown, err := listKeyHintJSON(WithLocalOperator(t.Context()), fx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(shown, keyHintWant) {
		t.Fatalf("the operator control does not show the hint, the test proves nothing: %s", shown)
	}
}

func TestConnectionListAnswersWhenTheVaultCannotBeRead(t *testing.T) {
	fx := keyHintFixture(t, state.LocalPersonID)
	if err := os.WriteFile(vault.FilePath(fx.tokens.dir), []byte("not a vault"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := vault.Open(t.Context(), fx.tokens.dir); err == nil {
		t.Fatal("the damaged vault still opens: the test does not exercise a read failure")
	}
	out, err := listKeyHintJSON(WithLocalOperator(t.Context()), fx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"id":"`+keyHintConnection+`"`) {
		t.Fatalf("connection list --json = %s, want the connection listed", out)
	}
	if strings.Contains(out, "keyHint") || strings.Contains(out, keyHintSecret) {
		t.Fatalf("connection list --json carries a hint or the key after a vault failure: %s", out)
	}
}

func TestConnectionListTextDoesNotOpenTheVault(t *testing.T) {
	fx := keyHintFixture(t, state.LocalPersonID)
	if err := os.WriteFile(vault.FilePath(fx.tokens.dir), []byte("not a vault"), 0o600); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	family := connectionFamily{messages: newHostMessages(), store: fx.store, catalog: fx.catalog}
	text, err := family.listRun(WithLocalOperator(t.Context()), contracts.Input{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cli.Render(clitext.NewMessages(), text, nil, false, i18n.English); err != nil {
		t.Fatal(err)
	}
	if logs.Len() != 0 {
		t.Fatalf("connection list in text read the vault: %s", logs.String())
	}
	if _, err := family.listRun(WithLocalOperator(t.Context()), contracts.Input{JSON: true}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(logs.String(), "vault cannot be read") {
		t.Fatalf("connection list --json did not read the vault: %q", logs.String())
	}
}

func TestKeyHintShowsAtMostThePublicVendorPrefixAndTheLastFourCharacters(t *testing.T) {
	tests := []struct {
		name, key, want string
	}{
		{name: "a known vendor prefix is kept", key: keyHintSecret, want: "sk-ant…4f2a"},
		{name: "a project key keeps its public prefix", key: "sk-proj-AbCdEfGhIjKlMnOpQrStUv-4f2a", want: "sk-proj…4f2a"},
		{name: "a generic sk key keeps its public prefix", key: "sk-abcdefghijklmnopqrstuvwxyz0123wxyz", want: "sk…wxyz"},
		{name: "a short key has no hint", key: "sk-ant-short-4f2a", want: ""},
		{name: "a key whose prefix is not a known vendor shows only the tail", key: "ab-cdefg-ijklmnopqrstuvwxyz0123wxyz", want: "…wxyz"},
		{name: "a key without a dash shows only the tail", key: "abcdefghijklmnopqrstuvwxyz0123wxyz", want: "…wxyz"},
		{name: "a long first segment is not a prefix", key: "abcdefgh-ijklmnop-qrstuvwxyz0123wxyz", want: "…wxyz"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := keyHint(tt.key); got != tt.want {
				t.Fatalf("keyHint(%q) = %q, want %q", tt.key, got, tt.want)
			}
		})
	}
}
