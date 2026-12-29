package host

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalview"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type ownerDeclaringGateway struct {
	kindGateway

	owner string
}

func (g *ownerDeclaringGateway) OwnerIdentity() string { return g.owner }

const declaredOwner = "chat:7"

func ownedHub(t *testing.T) (*hub, *state.State) {
	t.Helper()
	st, err := state.LoadState(t.TempDir() + "/state.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Name: "revue", Person: authz.LocalPersonID}, nil); err != nil {
		t.Fatal(err)
	}
	h := authzHub(t, st, []string{"session", "send"}, []string{"session", "pick"}, []string{"session", "watch"})
	h.door.gateways = []Deps{{Gateway: gateway.Degrade(&ownerDeclaringGateway{kindGateway: kindGateway{kind: "chat"}, owner: declaredOwner})}}
	return h, st
}

func TestTheOwnerAGatewayDeclaresActsAsTheLocalPersonWithoutALink(t *testing.T) {
	h, st := ownedHub(t)
	ctx := contracts.WithPrincipal(context.Background(), "chat:7")
	if _, err := h.door.authorize(ctx, []string{"session", "send", "revue"}); err != nil {
		t.Fatalf("the declared owner was refused: %v", err)
	}
	if person, linked := st.PersonOf("chat:7"); !linked || person != authz.LocalPersonID {
		t.Fatalf("chat:7 belongs to %q (linked %v), want the local person", person, linked)
	}
}

func TestTheDeclaredOwnerMayWatchEventsOnceIdentified(t *testing.T) {
	h, st := ownedHub(t)
	principal := authz.Principal{ID: declaredOwner}
	if h.door.mayWatchEvents(principal) {
		t.Fatal("the watch predicate linked an unlinked declared owner by itself")
	}
	if _, linked := st.PersonOf(declaredOwner); linked {
		t.Fatal("the watch predicate wrote a link")
	}
	if !h.door.mayWatchEvents(h.door.gate().Identified(principal)) {
		t.Fatal("the declared owner, identified and unlinked, could not watch events")
	}
	if person, _ := st.PersonOf(declaredOwner); person != authz.LocalPersonID {
		t.Fatalf("the identified owner is linked to %q, want the local person", person)
	}
}

func TestTheDeclaredOwnerMayWatchEventsWhenAHumanIsAssigned(t *testing.T) {
	h, _ := ownedHub(t)
	if _, err := h.st.SetRole("chat:9", "member", ""); err != nil {
		t.Fatal(err)
	}
	owner := h.door.gate().Identified(authz.Principal{ID: declaredOwner})
	if holder, err := h.door.gate().HolderOf(owner); err != nil || holder != authz.Human(authz.RoleOwner) {
		t.Fatalf("the identified owner holds %v (%v), want owner", holder, err)
	}
	if !h.door.mayWatchEvents(owner) {
		t.Fatal("the declared owner could not watch events beside a human assignment")
	}
}

func TestAnotherIdentityOfTheSameGatewayStaysUnlinked(t *testing.T) {
	h, st := ownedHub(t)
	if _, err := st.SetRole("chat:8", "operator", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := h.door.authorize(contracts.WithPrincipal(context.Background(), "chat:8"), []string{"session", "send", "revue"}); err == nil {
		t.Fatal("an identity the gateway does not declare acted without a link")
	}
	if _, linked := st.PersonOf("chat:8"); linked {
		t.Fatal("an undeclared identity was linked")
	}
}

func TestADeclaredOwnerAlreadyLinkedToSomeoneElseKeepsThatLink(t *testing.T) {
	h, st := ownedHub(t)
	if err := st.AddPerson(organisation.Person{ID: "sam"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.LinkIdentities("sam", []string{"chat:7"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetRole("chat:7", "operator", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := h.door.authorize(contracts.WithPrincipal(context.Background(), "chat:7"), []string{"session", "send", "revue"}); err == nil {
		t.Fatal("an identity linked to sam acted on the local person's session")
	}
	if person, _ := st.PersonOf("chat:7"); person != "sam" {
		t.Fatalf("chat:7 moved to %q, want it kept on sam", person)
	}
}

func TestTheDeclaredOwnerAnswersAnApprovalForTheWholeSessionOnceRolesExist(t *testing.T) {
	h, st := ownedHub(t)
	if _, err := st.SetRole("chat:9", "member", ""); err != nil {
		t.Fatal(err)
	}
	pick := []string{"session", "pick", "--name=revue", "--value=" + approvalview.Pick("a1", approvaldesk.ForSession)}
	ctx := contracts.WithPrincipal(context.Background(), "chat:7")
	if _, err := h.door.authorize(ctx, pick); err != nil {
		t.Fatalf("the declared owner could not answer for the whole session: %v", err)
	}
}

func TestAnUnlinkedMemberAnswersTheAgentsQuestionButNotAnApproval(t *testing.T) {
	h, _ := ownedHub(t)
	member := contracts.WithPrincipal(context.Background(), "chat:8")
	if _, err := h.door.authorize(member, []string{"session", "pick", "--name=revue", "--value=yes"}); err != nil {
		t.Fatalf("an unlinked member could not answer the agent's question: %v", err)
	}
	if _, err := h.door.authorize(member, []string{"session", "pick", "--name=revue", "--value=" + approvalview.Pick("a1", approvaldesk.Once)}); err == nil {
		t.Fatal("an unlinked member answered an approval")
	}
}

func TestALinkedViewerCannotAnswerTheAgentsQuestionButAMemberCan(t *testing.T) {
	h, st := ownedHub(t)
	if _, err := st.LinkIdentities(authz.LocalPersonID, []string{"chat:8", "chat:9"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetRole("chat:8", "viewer", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetRole("chat:9", "member", ""); err != nil {
		t.Fatal(err)
	}
	pick := []string{"session", "pick", "--name=revue", "--value=yes"}
	if _, err := h.door.authorize(contracts.WithPrincipal(context.Background(), "chat:8"), pick); err == nil {
		t.Fatal("a linked viewer answered the agent's question")
	}
	if _, err := h.door.authorize(contracts.WithPrincipal(context.Background(), "chat:9"), pick); err != nil {
		t.Fatalf("a linked member could not answer the agent's question: %v", err)
	}
}

func TestALinkedMemberCannotAnswerAQuestionOnSomeoneElsesSession(t *testing.T) {
	h, st := ownedHub(t)
	if err := st.AddPerson(organisation.Person{ID: "sam"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.LinkIdentities("sam", []string{"chat:9"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetRole("chat:9", "member", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := h.door.authorize(contracts.WithPrincipal(context.Background(), "chat:9"), []string{"session", "pick", "--name=revue", "--value=yes"}); err == nil {
		t.Fatal("sam's member identity answered a question on the local person's session")
	}
}

func TestASessionCannotAnswerItsChildsQuestion(t *testing.T) {
	h, st := ownedHub(t)
	if err := st.AddSessionInSlot(state.Session{Name: "helper", Person: authz.LocalPersonID, Parent: "revue"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := h.door.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("revue")), []string{"session", "pick", "--name=helper", "--value=yes"}); err == nil {
		t.Fatal("a session answered its child's question")
	}
}
