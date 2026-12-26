package connection

import (
	"context"
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
)

const hintedKey = "sk-proj-0123456789abcdefghijWXYZ"

func heldBy(token string, found bool, err error) TokenLoader {
	return func(context.Context, string) (string, bool, error) { return token, found, err }
}

func TestAHeldKeyNamesItsStoreForAnOperator(t *testing.T) {
	one := withKeyFacts(t.Context(), heldBy(hintedKey, true, nil), Caller{Operator: true}, Listed{ID: "c1", Owner: "alice"})
	if one.KeyStore != KeyStoreVault {
		t.Fatalf("KeyStore = %q, want %q", one.KeyStore, KeyStoreVault)
	}
	if one.KeyHint != "sk-proj…WXYZ" {
		t.Fatalf("KeyHint = %q, want the operator to see the key ends", one.KeyHint)
	}
}

func TestAHeldKeyHidesItsHintFromASession(t *testing.T) {
	one := withKeyFacts(t.Context(), heldBy(hintedKey, true, nil), Caller{Session: "s1", Operator: true}, Listed{ID: "c1", Owner: "alice"})
	if one.KeyStore != KeyStoreVault {
		t.Fatalf("KeyStore = %q, want the store named even to a session", one.KeyStore)
	}
	if one.KeyHint != "" {
		t.Fatalf("KeyHint = %q, a session must never see the key", one.KeyHint)
	}
}

func TestAConnectionWithoutAKeyHasNoStore(t *testing.T) {
	one := withKeyFacts(t.Context(), heldBy("", false, nil), Caller{Operator: true}, Listed{ID: "c1"})
	if one.KeyStore != "" || one.KeyHint != "" {
		t.Fatalf("a connection with no key got store %q and hint %q", one.KeyStore, one.KeyHint)
	}
}

func TestAVaultFailureLeavesTheConnectionUnmarked(t *testing.T) {
	one := withKeyFacts(t.Context(), heldBy(hintedKey, true, errors.New("locked")), Caller{Operator: true}, Listed{ID: "c1"})
	if one.KeyStore != "" || one.KeyHint != "" {
		t.Fatalf("an unreadable vault must not mark the connection: store %q hint %q", one.KeyStore, one.KeyHint)
	}
}

func TestAHeldKeyNamesItsIssuerFromItsDeclaration(t *testing.T) {
	one := withKeyFacts(t.Context(), heldBy(hintedKey, true, nil), Caller{Session: "s1"}, Listed{ID: "c1", Type: backendfixture.Kind})
	if one.Issuer != backendfixture.TokenIssuer {
		t.Fatalf("Issuer = %q, want the token issuer %q even to a session", one.Issuer, backendfixture.TokenIssuer)
	}
}

func TestAConnectionWithoutAKeyHasNoIssuer(t *testing.T) {
	one := withKeyFacts(t.Context(), heldBy("", false, nil), Caller{Operator: true}, Listed{ID: "c1", Type: backendfixture.Kind})
	if one.Issuer != "" {
		t.Fatalf("a connection with no key got issuer %q", one.Issuer)
	}
}
