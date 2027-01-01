package host

import (
	"context"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestAnIdentityLinkedToAlexIsRefusedOnSamsSessionWhenTextIsMissing(t *testing.T) {
	h, st := linkedHub(t, []state.Session{{Name: "revue", Person: "sam"}, {Name: "alexs", Person: "alex"}})
	for _, person := range []string{"sam", "alex"} {
		if err := st.AddPerson(organisation.Person{ID: person}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.LinkIdentities("alex", []string{"chat:1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetRole("chat:1", "operator", ""); err != nil {
		t.Fatal(err)
	}
	ctx := contracts.WithPrincipal(context.Background(), "chat:1")
	if _, err := h.door.authorize(ctx, []string{"session", "send", "--name", "revue"}); err == nil {
		t.Fatal("an identity linked to alex was allowed on sam's session because a required param was missing")
	}
}

func TestAnIdentityLinkedToAlexIsRefusedOnSamsSessionWhateverTheFlagOrder(t *testing.T) {
	h, st := linkedHub(t, []state.Session{{Name: "revue", Person: "sam"}, {Name: "alexs", Person: "alex"}})
	for _, person := range []string{"sam", "alex"} {
		if err := st.AddPerson(organisation.Person{ID: person}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.LinkIdentities("alex", []string{"chat:1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetRole("chat:1", "operator", ""); err != nil {
		t.Fatal(err)
	}
	ctx := contracts.WithPrincipal(context.Background(), "chat:1")
	orders := map[string][]string{
		"unknown flag before name": {"session", "send", "--inconnu", "x", "--name", "revue", "--text", "bonjour"},
		"unknown flag after name":  {"session", "send", "--name", "revue", "--inconnu", "x", "--text", "bonjour"},
		"text without value":       {"session", "send", "--text", "--name", "revue"},
	}
	for label, args := range orders {
		_, err := h.door.authorize(ctx, args)
		if err == nil {
			t.Fatalf("%s: an identity linked to alex was allowed on sam's session", label)
		}
		if strings.Contains(err.Error(), "bonjour") {
			t.Fatalf("%s: refusal %q shows the text", label, err)
		}
		if !strings.Contains(err.Error(), "revue") {
			t.Fatalf("%s: refusal %q does not name the session", label, err)
		}
	}
}
