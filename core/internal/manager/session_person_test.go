package manager

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestASessionStartedByAnIdentityBelongsToItsPerson(t *testing.T) {
	h, _, _ := homedRenamedHandler(t)
	if err := h.st.AddPerson(state.Person{ID: "sam", Identities: []string{"discord:1"}}); err != nil {
		t.Fatal(err)
	}
	ctx := contracts.WithPrincipal(context.Background(), "discord:1")
	if _, err := h.sessionCreateRun(ctx, args("name", "alpha")); err != nil {
		t.Fatalf("create alpha: %v", err)
	}
	if got := h.st.PersonOfSession("alpha"); got != "sam" {
		t.Fatalf("alpha belongs to %q, want sam", got)
	}
}

func TestASessionStartedWithoutAnIdentityBelongsToTheLocalPerson(t *testing.T) {
	h, _, _ := homedRenamedHandler(t)
	if _, err := h.sessionCreateRun(context.Background(), args("name", "alpha")); err != nil {
		t.Fatalf("create alpha: %v", err)
	}
	if got := h.st.PersonOfSession("alpha"); got != state.LocalPersonID {
		t.Fatalf("alpha belongs to %q, want local", got)
	}
}
