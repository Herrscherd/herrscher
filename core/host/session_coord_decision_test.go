package host

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func coordHubLinked(t *testing.T, identity, person, role string, verbs ...[]string) (*hub, *state.State) {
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
	for _, id := range []string{"sam", "alex"} {
		if err := st.AddPerson(state.Person{ID: id}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.LinkIdentities(person, []string{identity}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetRole(identity, role, ""); err != nil {
		t.Fatal(err)
	}
	return withPersonFamily(t, authzHub(t, st, verbs...)), st
}

func judgedByTheTree(t *testing.T, h *hub, ctx context.Context, args []string) (admission, error) {
	t.Helper()
	if _, _, ok := h.reg.Index().Resolve(args); !ok {
		t.Fatalf("%v does not resolve in the mounted tree, the decision would be vacuous", args)
	}
	return h.authorize(ctx, args)
}

func admittedWithoutAQuestion(t *testing.T, h *hub, ctx context.Context, args []string) error {
	t.Helper()
	adm, err := judgedByTheTree(t, h, ctx, args)
	if err != nil {
		return err
	}
	if adm.how == admittedAsked {
		t.Fatalf("%v was escalated to a question, want it allowed", args)
	}
	return nil
}

func refusedOrAsked(t *testing.T, h *hub, ctx context.Context, args []string) {
	t.Helper()
	adm, err := judgedByTheTree(t, h, ctx, args)
	if err == nil && adm.how != admittedAsked {
		t.Fatalf("%v was admitted without a question, want a refusal or a question", args)
	}
}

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
	refusedOrAsked(t, h, ctx, []string{"session", "send", "--name", "revue", "--text", "bonjour"})

}

func TestAMemberIdentityOfSamWritesIntoSamsSession(t *testing.T) {
	h, _ := coordHubLinked(t, "chat:3", "sam", "member", []string{"session", "send"})
	ctx := contracts.WithPrincipal(context.Background(), "chat:3")
	if err := admittedWithoutAQuestion(t, h, ctx, []string{"session", "send", "--name", "revue", "--text", "bonjour"}); err != nil {
		t.Fatalf("a member identity of sam was refused a write into sam's session: %v", err)
	}
}

func TestAMemberIdentityCannotFollowASession(t *testing.T) {
	h, _ := coordHubLinked(t, "chat:3", "sam", "member", []string{"session", "follow"})
	ctx := contracts.WithPrincipal(context.Background(), "chat:3")
	refusedOrAsked(t, h, ctx, []string{"session", "follow", "--name", "revue", "--gateway", followProbeKind})

}

func TestAnOperatorIdentityOfSamFollowsSamsSession(t *testing.T) {
	h, _ := coordHubLinked(t, "chat:3", "sam", "operator", []string{"session", "follow"})
	ctx := contracts.WithPrincipal(context.Background(), "chat:3")
	if err := admittedWithoutAQuestion(t, h, ctx, []string{"session", "follow", "--name", "revue", "--gateway", followProbeKind}); err != nil {
		t.Fatalf("an operator identity of sam was refused following sam's session: %v", err)
	}
}

func TestAnOperatorIdentityLinkedToAlexCannotFollowSamsSession(t *testing.T) {
	h, _ := coordHubLinked(t, "chat:3", "alex", "operator", []string{"session", "follow"})
	ctx := contracts.WithPrincipal(context.Background(), "chat:3")
	refusedOrAsked(t, h, ctx, []string{"session", "follow", "--name", "revue", "--gateway", followProbeKind})

}

func TestAnOwnerLinkedToAlexFollowsSamsSession(t *testing.T) {
	h, _ := coordHubLinked(t, "chat:3", "alex", "owner", []string{"session", "follow"})
	ctx := contracts.WithPrincipal(context.Background(), "chat:3")
	if err := admittedWithoutAQuestion(t, h, ctx, []string{"session", "follow", "--name", "revue", "--gateway", followProbeKind}); err != nil {
		t.Fatalf("an owner linked to alex was refused following sam's session: %v", err)
	}
}

func TestAnAgentOfSamsSessionWritesIntoItself(t *testing.T) {
	h, _ := coordHubLinked(t, "chat:3", "sam", "operator", []string{"session", "send"})
	ctx := withSessionPrincipal(context.Background(), "revue")
	if err := admittedWithoutAQuestion(t, h, ctx, []string{"session", "send", "--name", "revue", "--text", "bonjour"}); err != nil {
		t.Fatalf("an agent was refused a write into its own session: %v", err)
	}
}

func TestAnAgentOfSamsSessionCannotFollowASession(t *testing.T) {
	h, _ := coordHubLinked(t, "chat:3", "sam", "operator", []string{"session", "follow"})
	ctx := withSessionPrincipal(context.Background(), "revue")
	refusedOrAsked(t, h, ctx, []string{"session", "follow", "--name", "revue", "--gateway", followProbeKind})

}
