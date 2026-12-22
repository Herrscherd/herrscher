package host

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func followHubLinkedToAlex(t *testing.T, role string) *hub {
	t.Helper()
	st, err := state.LoadState(t.TempDir() + "/state.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, session := range []state.Session{{Name: "revue", Person: "sam"}, {Name: "alexs", Person: "alex"}} {
		if err := st.AddSessionInSlot(session, nil); err != nil {
			t.Fatal(err)
		}
	}
	for _, person := range []string{"sam", "alex"} {
		if err := st.AddPerson(state.Person{ID: person}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.LinkIdentities("alex", []string{"chat:1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetRole("chat:1", role, ""); err != nil {
		t.Fatal(err)
	}
	return withPersonFamily(t, authzHub(t, st, []string{"session", "follow"}))
}

func TestAnOwnerLinkedToAlexFollowsSamsSession(t *testing.T) {
	h := followHubLinkedToAlex(t, "owner")
	ctx := contracts.WithPrincipal(context.Background(), "chat:1")
	if _, err := h.authorize(ctx, []string{"session", "follow", "--name", "revue", "--gateway", followProbeKind}); err != nil {
		t.Fatalf("an owner linked to alex was refused following sam's session: %v", err)
	}
}

func TestAnOperatorLinkedToAlexCannotFollowSamsSession(t *testing.T) {
	h := followHubLinkedToAlex(t, "operator")
	ctx := contracts.WithPrincipal(context.Background(), "chat:1")
	if _, err := h.authorize(ctx, []string{"session", "follow", "--name", "revue", "--gateway", followProbeKind}); err == nil {
		t.Fatal("an operator linked to alex followed sam's session")
	}
}
