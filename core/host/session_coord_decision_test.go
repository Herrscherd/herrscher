package host

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestAViewerIdentityIsRefusedASessionWriteWithoutAQuestion(t *testing.T) {
	h, st := linkedHub(t, []state.Session{{Name: "revue", Person: "sam"}})
	if err := st.AddPerson(state.Person{ID: "sam"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.LinkIdentities("sam", []string{"chat:2"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetRole("chat:2", "viewer", ""); err != nil {
		t.Fatal(err)
	}
	ctx := contracts.WithPrincipal(context.Background(), "chat:2")
	if _, err := h.authorize(ctx, []string{"session", "send", "--name", "revue", "--text", "bonjour"}); err == nil {
		t.Fatal("a viewer identity wrote into a session")
	}
}
