package host

import (
	"context"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func chatHub(t *testing.T, st *state.State, verbs ...[]string) *hub {
	t.Helper()
	h := authzHub(t, st, verbs...)
	h.sessions = newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	return h
}

const linkedChatIdentity = "chat:1"

func linkedGateway(t *testing.T, st *state.State, role string) {
	t.Helper()
	if err := st.AddPerson(state.Person{ID: "alex"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.LinkIdentities("alex", []string{linkedChatIdentity}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetRole(linkedChatIdentity, role, ""); err != nil {
		t.Fatal(err)
	}
}

func TestSendRefusesAGatewayWhoseRoleMayNotSend(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue", Person: "sam"}}, nil)
	linkedGateway(t, st, "viewer")
	h := chatHub(t, st, []string{"session", "send"})
	err := h.Send(contracts.WithPrincipal(context.Background(), "chat:1"), "revue", contracts.Inbound{Text: "salut"})
	if err == nil || errors.Is(err, contracts.ErrNoSession) {
		t.Fatalf("a viewer's message was let through to the session: %v", err)
	}
}

func TestSendRefusesAGatewayIdentityOnAnotherPersonsSession(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue", Person: "sam"}}, nil)
	linkedGateway(t, st, "operator")
	h := chatHub(t, st, []string{"session", "send"})
	err := h.Send(contracts.WithPrincipal(context.Background(), "chat:1"), "revue", contracts.Inbound{Text: "salut"})
	if err == nil || errors.Is(err, contracts.ErrNoSession) {
		t.Fatalf("an identity linked to alex wrote into sam's session: %v", err)
	}
}

func TestSendAdmitsAnUnlinkedIdentityEvenWhenRolesExist(t *testing.T) {
	st := authzState(t, nil, nil)
	if _, err := st.SetRole("chat:9", "viewer", ""); err != nil {
		t.Fatal(err)
	}
	h := chatHub(t, st, []string{"session", "send"})
	err := h.Send(contracts.WithPrincipal(context.Background(), "chat:9"), "support", contracts.Inbound{Text: "bonjour"})
	if !errors.Is(err, contracts.ErrNoSession) {
		t.Fatalf("an unlinked identity was not admitted to talk: %v", err)
	}
}

func TestSendToAnAbsentSessionGivesErrNoSession(t *testing.T) {
	st := authzState(t, nil, nil)
	h := chatHub(t, st, []string{"session", "send"})
	err := h.Send(withLocalPrincipal(context.Background()), "absente", contracts.Inbound{Text: "x"})
	if !errors.Is(err, contracts.ErrNoSession) {
		t.Fatalf("a message to an absent session gave %v, want ErrNoSession", err)
	}
}

func TestSendWithoutAPrincipalTrustsTheCallerAndGivesErrNoSessionWhenAbsent(t *testing.T) {
	st := authzState(t, nil, nil)
	h := chatHub(t, st, []string{"session", "send"})
	if err := h.Send(context.Background(), "absente", contracts.Inbound{Text: "x"}); !errors.Is(err, contracts.ErrNoSession) {
		t.Fatalf("a call without a principal gave %v, want ErrNoSession", err)
	}
}

func TestCreateFromAGatewayWhoseRoleMayNotCreateIsRefused(t *testing.T) {
	var got contracts.Input
	h := hubWith(t, []string{"session", "create"}, &got)
	linkedGateway(t, h.st, "member")
	if _, err := h.Create(contracts.WithPrincipal(context.Background(), "chat:1"), contracts.CreateSession{Name: "main"}); err == nil {
		t.Fatal("a member created a session")
	}
	if got.Get("name") != "" {
		t.Fatalf("a refused create still ran with %+v", got.Args)
	}
}

func TestCreateFromALinkedOwnerRunsAndKeepsItsName(t *testing.T) {
	var got contracts.Input
	h := hubWith(t, []string{"session", "create"}, &got)
	linkedGateway(t, h.st, "owner")
	if _, err := h.Create(contracts.WithPrincipal(context.Background(), "chat:1"), contracts.CreateSession{Name: "main"}); err != nil {
		t.Fatalf("an owner's create was refused: %v", err)
	}
	if got.Get("name") != "main" {
		t.Fatalf("an owner's create did not run: %+v", got.Args)
	}
}

func TestCreateArgsCarriesHostModelAccountAndEffort(t *testing.T) {
	args := createArgs(contracts.CreateSession{Name: "main", Host: "box", Model: "spec-model", Account: "acct", Effort: "high"}, "", "")
	for key, want := range map[string]string{"host": "box", "model": "spec-model", "account": "acct", "effort": "high"} {
		if args[key] != want {
			t.Fatalf("%s = %q, want %q (args %+v)", key, args[key], want, args)
		}
	}
}

func TestCreateArgsKeepsTheCoordinatedModelOverTheSpecModel(t *testing.T) {
	args := createArgs(contracts.CreateSession{Name: "main", Model: "spec-model"}, "acme", "coordinated-model")
	if args["model"] != "coordinated-model" {
		t.Fatalf("model = %q, the coordinated model must win over the spec model", args["model"])
	}
	if args["vendor"] != "acme" {
		t.Fatalf("vendor = %q, want acme", args["vendor"])
	}
}

func TestCreateArgsOmitsUnsetHostModelAccountAndEffort(t *testing.T) {
	args := createArgs(contracts.CreateSession{Name: "main"}, "", "")
	for _, key := range []string{"host", "model", "account", "effort"} {
		if _, ok := args[key]; ok {
			t.Fatalf("unset %s must be absent: %+v", key, args)
		}
	}
}

func TestSendRefusesAnUnlinkedIdentityOnAPersonsSession(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue", Person: "sam"}}, nil)
	h := chatHub(t, st, []string{"session", "send"})
	err := h.Send(contracts.WithPrincipal(context.Background(), "chat:9"), "revue", contracts.Inbound{Text: "salut"})
	if err == nil || errors.Is(err, contracts.ErrNoSession) {
		t.Fatalf("an identity nobody holds wrote into sam's session: %v", err)
	}
}

func TestSendRefusesAReservedPrincipalForgedByAGateway(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue"}}, nil)
	h := chatHub(t, st, []string{"session", "send"})
	for _, forged := range []string{"local", "session:autre"} {
		err := h.Send(contracts.WithPrincipal(context.Background(), forged), "revue", contracts.Inbound{Text: "salut"})
		if err == nil || errors.Is(err, contracts.ErrNoSession) {
			t.Fatalf("a gateway claiming %q wrote into the owner's session: %v", forged, err)
		}
	}
}

func TestCreateRefusesAReservedPrincipalForgedByAGateway(t *testing.T) {
	var got contracts.Input
	h := hubWith(t, []string{"session", "create"}, &got)
	if _, err := h.Create(contracts.WithPrincipal(context.Background(), "local"), contracts.CreateSession{Name: "main"}); err == nil {
		t.Fatal("a gateway claiming local created a session")
	}
	if got.Get("name") != "" {
		t.Fatalf("a refused create still ran with %+v", got.Args)
	}
}

func TestCreateFromAnUnlinkedIdentityDropsItsMachineAndAccountChoices(t *testing.T) {
	var got contracts.Input
	h := hubWith(t, []string{"session", "create"}, &got)
	spec := contracts.CreateSession{Name: "support", Project: "aide", Repo: "/srv/secret", Clone: "acme/private", Host: "box", Model: "big", Account: "autre", Effort: "high", Cmd: "sh", Backend: "autre", Parent: "revue", Base: "dev", Extractor: "x", Journal: "j"}
	if _, err := h.Create(contracts.WithPrincipal(context.Background(), "chat:9"), spec); err != nil {
		t.Fatalf("an unlinked identity could not open a session: %v", err)
	}
	if got.Get("name") != "support" {
		t.Fatalf("the create did not run: %+v", got.Args)
	}
	if got.Get("project") != "aide" {
		t.Fatalf("the project picked in the channel was lost: %+v", got.Args)
	}
	for _, key := range []string{"repo", "clone", "host", "model", "account", "effort", "cmd", "backend", "parent", "base", "extractor", "journal"} {
		if got.Get(key) != "" {
			t.Fatalf("an unlinked identity chose %s=%q", key, got.Get(key))
		}
	}
}

func TestCreateCoordinatedFromAnUnlinkedIdentityDropsTheCoordinatedModel(t *testing.T) {
	var got contracts.Input
	h := hubWith(t, []string{"session", "create"}, &got)
	if _, err := h.CreateCoordinated(contracts.WithPrincipal(context.Background(), "chat:9"), contracts.CreateSession{Name: "support"}, "acme", "big"); err != nil {
		t.Fatalf("an unlinked identity could not open a session: %v", err)
	}
	if got.Get("model") != "" || got.Get("vendor") != "" {
		t.Fatalf("a guest session kept a chosen model: %+v", got.Args)
	}
}

func TestSendAdmitsAnUnlinkedIdentityOnALocalSession(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "support", Person: state.LocalPersonID}}, nil)
	h := chatHub(t, st, []string{"session", "send"})
	err := h.Send(contracts.WithPrincipal(context.Background(), "chat:9"), "support", contracts.Inbound{Text: "bonjour"})
	if !errors.Is(err, contracts.ErrNoSession) {
		t.Fatalf("an unlinked identity was refused on a session of local: %v", err)
	}
}

func TestAPlainChoiceFromAnUnlinkedIdentityReachesOnlyALocalSession(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "support"}, {Name: "revue", Person: "sam"}}, nil)
	h := authzHub(t, st, []string{"session", "pick"})
	ctx := contracts.WithPrincipal(context.Background(), "chat:9")
	if _, err := h.authorize(ctx, []string{"session", "pick", "--name=support", "--value=oui"}); err != nil {
		t.Fatalf("a plain choice on a session of local was refused: %v", err)
	}
	if _, err := h.authorize(ctx, []string{"session", "pick", "--name=revue", "--value=oui"}); err == nil {
		t.Fatal("an identity nobody holds answered a choice in sam's session")
	}
}

func TestAPlainChoiceFromAForgedReservedPrincipalIsRefused(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "support"}}, nil)
	h := authzHub(t, st, []string{"session", "pick"})
	for _, forged := range []string{"local", "session:autre", "device:phone"} {
		if _, err := h.authorize(contracts.WithPrincipal(context.Background(), forged), []string{"session", "pick", "--name=support", "--value=oui"}); err == nil {
			t.Fatalf("a gateway claiming %q answered a choice", forged)
		}
	}
}

func TestSendRefusedToAGatewayGivesAccessRefusedWithAReason(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue", Person: "sam"}}, nil)
	linkedGateway(t, st, "viewer")
	h := chatHub(t, st, []string{"session", "send"})
	err := h.Send(contracts.WithPrincipal(context.Background(), "chat:1"), "revue", contracts.Inbound{Text: "salut"})
	if !errors.Is(err, contracts.ErrAccessRefused) {
		t.Fatalf("a viewer's refused message gave %v, want ErrAccessRefused", err)
	}
	if err.Error() == "" {
		t.Fatal("the refusal given to the gateway has no reason")
	}
	if got := contracts.NoticeOf(err).Code; got != contracts.CodeAccessRefused {
		t.Fatalf("the refusal notice is %v, want CodeAccessRefused", got)
	}
}

func TestCreateRefusedToAGatewayGivesAccessRefusedWithAReason(t *testing.T) {
	var got contracts.Input
	h := hubWith(t, []string{"session", "create"}, &got)
	linkedGateway(t, h.st, "member")
	_, err := h.Create(contracts.WithPrincipal(context.Background(), "chat:1"), contracts.CreateSession{Name: "main"})
	if !errors.Is(err, contracts.ErrAccessRefused) {
		t.Fatalf("a member's refused create gave %v, want ErrAccessRefused", err)
	}
	if err.Error() == "" {
		t.Fatal("the refusal given to the gateway has no reason")
	}
	if contracts.NoticeOf(err).Code != contracts.CodeAccessRefused {
		t.Fatalf("the refusal notice is not CodeAccessRefused: %v", err)
	}
}

func TestSendFromAnUnlinkedIdentityOnAPersonsSessionKeepsItsCauseUnderAccessRefused(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue", Person: "sam"}}, nil)
	h := chatHub(t, st, []string{"session", "send"})
	err := h.Send(contracts.WithPrincipal(context.Background(), "chat:9"), "revue", contracts.Inbound{Text: "salut"})
	if !errors.Is(err, contracts.ErrAccessRefused) {
		t.Fatalf("an unlinked identity's refusal gave %v, want ErrAccessRefused", err)
	}
	if !errors.Is(err, errIdentityUnlinked) {
		t.Fatalf("the refusal lost its cause: %v", err)
	}
}

func TestSendToAnAbsentSessionByALinkedOperatorGivesErrNoSession(t *testing.T) {
	st := authzState(t, nil, nil)
	linkedGateway(t, st, "operator")
	h := chatHub(t, st, []string{"session", "send"})
	err := h.Send(contracts.WithPrincipal(context.Background(), "chat:1"), "absente", contracts.Inbound{Text: "x"})
	if !errors.Is(err, contracts.ErrNoSession) {
		t.Fatalf("a message to an absent session gave %v, want ErrNoSession", err)
	}
}
