package manager

import (
	"context"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestASessionStartedByAnIdentityBelongsToItsPerson(t *testing.T) {
	h, _, _ := homedRenamedHandler(t)
	if err := h.st.AddPerson(state.Person{ID: "sam", Identities: []string{"chat:1"}}); err != nil {
		t.Fatal(err)
	}
	ctx := contracts.WithPrincipal(context.Background(), "chat:1")
	if _, err := h.sessionCreateRun(ctx, args("name", "alpha")); err != nil {
		t.Fatalf("create alpha: %v", err)
	}
	if got := h.st.PersonOfSession("alpha"); got != "sam" {
		t.Fatalf("alpha belongs to %q, want sam", got)
	}
}

func TestASessionStartedWithoutAnIdentityBelongsToTheLocalPerson(t *testing.T) {
	h, _, _ := homedRenamedHandler(t)
	if _, err := h.sessionCreateRun(localCtx(), args("name", "alpha")); err != nil {
		t.Fatalf("create alpha: %v", err)
	}
	if got := h.st.PersonOfSession("alpha"); got != state.LocalPersonID {
		t.Fatalf("alpha belongs to %q, want local", got)
	}
}

func TestASessionStartedByAnUnlinkedIdentityIsAGuest(t *testing.T) {
	h, _, _ := homedRenamedHandler(t)
	ctx := contracts.WithPrincipal(context.Background(), "chat:9")
	if _, err := h.sessionCreateRun(ctx, args("name", "alpha")); err != nil {
		t.Fatalf("create alpha: %v", err)
	}
	if !h.st.IsGuestSession("alpha") {
		t.Fatal("a session opened by an identity nobody linked must run as a guest")
	}
}

func TestASessionStartedByALinkedIdentityIsNotAGuest(t *testing.T) {
	h, _, _ := homedRenamedHandler(t)
	if err := h.st.AddPerson(state.Person{ID: "sam", Identities: []string{"chat:1"}}); err != nil {
		t.Fatal(err)
	}
	for _, principal := range []string{authz.LocalPrincipal, "chat:1", "session:parent", "device:phone"} {
		ctx := contracts.WithPrincipal(context.Background(), principal)
		name := "alpha" + principal
		name = strings.NewReplacer(":", "-").Replace(name)
		if _, err := h.sessionCreateRun(ctx, args("name", name)); err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		if h.st.IsGuestSession(name) {
			t.Fatalf("a session opened by %q must not be a guest", principal)
		}
	}
}
