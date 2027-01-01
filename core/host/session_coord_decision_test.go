package host

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const coordIdentity = "chat:3"

func coordHubLinked(t *testing.T, person, role string, verbs ...[]string) *hub {
	t.Helper()
	st, err := state.LoadState(t.TempDir() + "/state.json")
	if err != nil {
		t.Fatal(err)
	}
	sessions := []state.Session{{Name: "revue", Person: "sam"}, {Name: "alexs", Person: "alex"}}
	for i := range sessions {
		if err := st.AddSessionInSlot(sessions[i], nil); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"sam", "alex"} {
		if err := st.AddPerson(organisation.Person{ID: id}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.LinkIdentities(person, []string{coordIdentity}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetRole(coordIdentity, role, ""); err != nil {
		t.Fatal(err)
	}
	return withPersonFamily(t, authzHub(t, st, verbs...))
}

func judgedByTheTree(ctx context.Context, t *testing.T, h *hub, args []string) (admission.Grant, error) {
	t.Helper()
	if _, _, ok := h.reg.Index().Resolve(args); !ok {
		t.Fatalf("%v does not resolve in the mounted tree, the decision would be vacuous", args)
	}
	return h.door.authorize(ctx, args)
}

func admittedWithoutAQuestion(ctx context.Context, t *testing.T, h *hub, args []string) error {
	t.Helper()
	adm, err := judgedByTheTree(ctx, t, h, args)
	if err != nil {
		return err
	}
	if adm.Means == admission.Asked {
		t.Fatalf("%v was escalated to a question, want it allowed", args)
	}
	return nil
}

func refusedOrAsked(ctx context.Context, t *testing.T, h *hub, args []string) {
	t.Helper()
	adm, err := judgedByTheTree(ctx, t, h, args)
	if err == nil && adm.Means != admission.Asked {
		t.Fatalf("%v was admitted without a question, want a refusal or a question", args)
	}
}

func TestAViewerIdentityIsRefusedASessionWriteWithoutAQuestion(t *testing.T) {
	h, st := linkedHub(t, []state.Session{{Name: "revue", Person: "sam"}})
	if err := st.AddPerson(organisation.Person{ID: "sam"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.LinkIdentities("sam", []string{"chat:2"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetRole("chat:2", "viewer", ""); err != nil {
		t.Fatal(err)
	}
	ctx := contracts.WithPrincipal(context.Background(), "chat:2")
	refusedOrAsked(ctx, t, h, []string{"session", "send", "--name", "revue", "--text", "bonjour"})
}

func TestAMemberIdentityOfSamWritesIntoSamsSession(t *testing.T) {
	h := coordHubLinked(t, "sam", "member", []string{"session", "send"})
	ctx := contracts.WithPrincipal(context.Background(), coordIdentity)
	if err := admittedWithoutAQuestion(ctx, t, h, []string{"session", "send", "--name", "revue", "--text", "bonjour"}); err != nil {
		t.Fatalf("a member identity of sam was refused a write into sam's session: %v", err)
	}
}

func TestAMemberIdentityCannotFollowASession(t *testing.T) {
	h := coordHubLinked(t, "sam", "member", []string{"session", "follow"})
	ctx := contracts.WithPrincipal(context.Background(), coordIdentity)
	refusedOrAsked(ctx, t, h, []string{"session", "follow", "--name", "revue", "--gateway", followProbeKind})
}

func TestAnOperatorIdentityOfSamFollowsSamsSession(t *testing.T) {
	h := coordHubLinked(t, "sam", "operator", []string{"session", "follow"})
	ctx := contracts.WithPrincipal(context.Background(), coordIdentity)
	if err := admittedWithoutAQuestion(ctx, t, h, []string{"session", "follow", "--name", "revue", "--gateway", followProbeKind}); err != nil {
		t.Fatalf("an operator identity of sam was refused following sam's session: %v", err)
	}
}

func TestAnOperatorIdentityLinkedToAlexCannotFollowSamsSession(t *testing.T) {
	h := coordHubLinked(t, "alex", "operator", []string{"session", "follow"})
	ctx := contracts.WithPrincipal(context.Background(), coordIdentity)
	refusedOrAsked(ctx, t, h, []string{"session", "follow", "--name", "revue", "--gateway", followProbeKind})
}

func TestAnOwnerLinkedToAlexFollowsSamsSession(t *testing.T) {
	h := coordHubLinked(t, "alex", "owner", []string{"session", "follow"})
	ctx := contracts.WithPrincipal(context.Background(), coordIdentity)
	if err := admittedWithoutAQuestion(ctx, t, h, []string{"session", "follow", "--name", "revue", "--gateway", followProbeKind}); err != nil {
		t.Fatalf("an owner linked to alex was refused following sam's session: %v", err)
	}
}

func TestAnAgentOfSamsSessionWritesIntoItself(t *testing.T) {
	h := coordHubLinked(t, "sam", "operator", []string{"session", "send"})
	ctx := authz.WithPrincipal(context.Background(), authz.SessionPrincipal("revue"))
	if err := admittedWithoutAQuestion(ctx, t, h, []string{"session", "send", "--name", "revue", "--text", "bonjour"}); err != nil {
		t.Fatalf("an agent was refused a write into its own session: %v", err)
	}
}

func TestAnAgentOfSamsSessionCannotFollowASession(t *testing.T) {
	h := coordHubLinked(t, "sam", "operator", []string{"session", "follow"})
	ctx := authz.WithPrincipal(context.Background(), authz.SessionPrincipal("revue"))
	refusedOrAsked(ctx, t, h, []string{"session", "follow", "--name", "revue", "--gateway", followProbeKind})
}
