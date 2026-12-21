package host

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
	"unicode/utf8"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func chatHub(t *testing.T, st *state.State, verbs ...[]string) *hub {
	t.Helper()
	h := authzHub(t, st, verbs...)
	h.sessions = newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	return h
}

func chatHubOver(t *testing.T, st *state.State, reg *cli.Registry) *hub {
	t.Helper()
	h := authzHubOver(t, st, reg)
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
	err := h.Send(WithLocalOperator(context.Background()), "absente", contracts.Inbound{Text: "x"})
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
	if got := err.Error(); got != accessNeedsRoleEN {
		t.Fatalf("reason = %q, want %q", got, accessNeedsRoleEN)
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
	if got := err.Error(); got != accessNeedsRoleEN {
		t.Fatalf("reason = %q, want %q", got, accessNeedsRoleEN)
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

const (
	accessOtherPersonEN = "herrscher: this session belongs to someone else: ask the operator for access"
	accessOtherPersonFR = "herrscher : cette session appartient à quelqu'un d'autre : demandez l'accès à l'opérateur"
	accessNeedsRoleEN   = "herrscher: this identity's role does not allow this action: ask the operator for a higher role"
	accessNeedsRoleFR   = "herrscher : le rôle de cette identité ne permet pas cette action : demandez à l'opérateur un rôle plus élevé"
	accessGenericEN     = "herrscher: this identity has no access to this session: ask the operator"
	accessUnlinkedEN    = "herrscher: this chat account is not linked to any herrscher person: ask the operator to link it"
	accessUnlinkedFR    = "herrscher : ce compte de chat n'est lié à aucune personne herrscher : demandez à l'opérateur de le lier"
	accessGenericFR     = "herrscher : cette identité n'a pas accès à cette session : demandez à l'opérateur"
	accessUnavailableEN = "access refusal text is empty or absent"
	accessUnavailableFR = "le texte du refus d'accès est vide ou absent"
)

func TestSendRefusalForAnotherPersonsSessionNamesNoOneAndGivesItsRemedy(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue", Person: "sam", Language: "en"}}, nil)
	linkedGateway(t, st, "member")
	h := chatHub(t, st, []string{"session", "send"})
	err := h.Send(contracts.WithPrincipal(context.Background(), linkedChatIdentity), "revue", contracts.Inbound{Text: "salut"})
	if !errors.Is(err, contracts.ErrAccessRefused) {
		t.Fatalf("a refusal of another person's session gave %v, want ErrAccessRefused", err)
	}
	reason := err.Error()
	for _, named := range []string{"sam", "alex", linkedChatIdentity} {
		if strings.Contains(reason, named) {
			t.Fatalf("the reason shown to the gateway names %q: %q", named, reason)
		}
	}
	if reason != accessOtherPersonEN {
		t.Fatalf("reason = %q, want %q", reason, accessOtherPersonEN)
	}
}

func TestSendRefusalForARoleNamesNoRoleNorPrincipal(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue", Person: "alex", Language: "en"}}, nil)
	linkedGateway(t, st, "viewer")
	h := chatHub(t, st, []string{"session", "send"})
	err := h.Send(contracts.WithPrincipal(context.Background(), linkedChatIdentity), "revue", contracts.Inbound{Text: "salut"})
	if !errors.Is(err, contracts.ErrAccessRefused) {
		t.Fatalf("a viewer's refused message gave %v, want ErrAccessRefused", err)
	}
	reason := err.Error()
	for _, named := range []string{"member", "viewer", linkedChatIdentity} {
		if strings.Contains(reason, named) {
			t.Fatalf("the reason shown to the gateway names %q: %q", named, reason)
		}
	}
	if reason != accessNeedsRoleEN {
		t.Fatalf("reason = %q, want %q", reason, accessNeedsRoleEN)
	}
}

func TestAccessRefusalReasonFollowsTheSessionLanguage(t *testing.T) {
	st := authzState(t, []state.Session{
		{Name: "revue-fr", Person: "sam", Language: "fr"},
		{Name: "revue-en", Person: "sam", Language: "en"},
	}, nil)
	linkedGateway(t, st, "operator")
	h := chatHub(t, st, []string{"session", "send"})
	ctx := contracts.WithPrincipal(context.Background(), linkedChatIdentity)
	for session, want := range map[string]string{"revue-fr": accessOtherPersonFR, "revue-en": accessOtherPersonEN} {
		err := h.Send(ctx, session, contracts.Inbound{Text: "salut"})
		if got := err.Error(); got != want {
			t.Fatalf("refusal on %s = %q, want %q", session, got, want)
		}
	}
}

func TestAccessRefusalReasonInFrenchForARoleRefusal(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue", Person: "alex", Language: "fr"}}, nil)
	linkedGateway(t, st, "viewer")
	h := chatHub(t, st, []string{"session", "send"})
	err := h.Send(contracts.WithPrincipal(context.Background(), linkedChatIdentity), "revue", contracts.Inbound{Text: "salut"})
	if got := err.Error(); got != accessNeedsRoleFR {
		t.Fatalf("reason = %q, want %q", got, accessNeedsRoleFR)
	}
}

func TestAccessRefusedLeavesAnErrorOutsideAccessUnchanged(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue", Language: "en"}}, nil)
	h := chatHub(t, st)
	boom := errors.New("the session store is closed")
	got := h.accessRefused(context.Background(), "revue", boom)
	if !errors.Is(got, boom) {
		t.Fatalf("a non-access error came back as %v, want it unchanged", got)
	}
	if errors.Is(got, contracts.ErrAccessRefused) {
		t.Fatal("a non-access error was turned into AccessRefused")
	}
}

func TestAccessRefusalHidesAnEnglishGuardReasonBehindTheGenericText(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue", Person: "sam", Language: "en"}}, nil)
	h := chatHub(t, st)
	guard := &accessDeniedError{Reason: `herrscher: session "sam" already restarted the daemon`}
	err := h.accessRefused(contracts.WithPrincipal(context.Background(), linkedChatIdentity), "revue", guard)
	if !errors.Is(err, contracts.ErrAccessRefused) {
		t.Fatalf("a guard refusal gave %v, want ErrAccessRefused", err)
	}
	if got := err.Error(); got != accessGenericEN {
		t.Fatalf("reason = %q, want the generic text %q", got, accessGenericEN)
	}
	if !errors.Is(err, guard) {
		t.Fatal("the guard refusal lost its cause")
	}
}

func TestAccessRefusalTextFallsBackToTheGenericReason(t *testing.T) {
	messages := newHostMessages()
	if got, err := accessRefusalText(messages, i18n.English, "access.refusal.absent"); err != nil || got != accessGenericEN {
		t.Fatalf("a missing key gave %q, %v, want the generic text %q", got, err, accessGenericEN)
	}
	if got, err := accessRefusalText(messages, i18n.French, "access.refusal.absent"); err != nil || got != accessGenericFR {
		t.Fatalf("a missing key in french gave %q, %v, want %q", got, err, accessGenericFR)
	}
}

func TestSendRefusalForAnUnlinkedIdentityInFrenchGivesItsRemedy(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue", Person: "sam", Language: "fr"}}, nil)
	h := chatHub(t, st, []string{"session", "send"})
	err := h.Send(contracts.WithPrincipal(context.Background(), "chat:9"), "revue", contracts.Inbound{Text: "salut"})
	if !errors.Is(err, contracts.ErrAccessRefused) {
		t.Fatalf("an unlinked identity's refusal gave %v, want ErrAccessRefused", err)
	}
	if got := err.Error(); got != accessUnlinkedFR {
		t.Fatalf("reason = %q, want %q", got, accessUnlinkedFR)
	}
}

func TestSendRefusalForAnUnlinkedIdentityGivesItsRemedy(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue", Person: "sam", Language: "en"}}, nil)
	h := chatHub(t, st, []string{"session", "send"})
	err := h.Send(contracts.WithPrincipal(context.Background(), "chat:9"), "revue", contracts.Inbound{Text: "salut"})
	if !errors.Is(err, contracts.ErrAccessRefused) {
		t.Fatalf("an unlinked identity's refusal gave %v, want ErrAccessRefused", err)
	}
	if got := err.Error(); got != accessUnlinkedEN {
		t.Fatalf("reason = %q, want %q", got, accessUnlinkedEN)
	}
}

func TestAccessRefusalWithAnUnmappedKindGivesTheGenericText(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue", Person: "sam", Language: "en"}}, nil)
	h := chatHub(t, st)
	err := h.accessRefused(contracts.WithPrincipal(context.Background(), linkedChatIdentity), "revue", &accessDeniedError{Refusal: authz.Refusal{Kind: authz.RefusalNoRole, Verb: "session send"}})
	if got := err.Error(); got != accessGenericEN {
		t.Fatalf("reason = %q, want the generic text %q", got, accessGenericEN)
	}
}

func refusalMessagesFrom(t *testing.T, en, fr string) *hostMessages {
	t.Helper()
	catalog, err := i18n.NewCatalog(nil, fstest.MapFS{
		"en.json": {Data: []byte(en)},
		"fr.json": {Data: []byte(fr)},
	})
	if err != nil {
		t.Fatal(err)
	}
	return &hostMessages{catalog: func() (*i18n.Catalog, error) { return catalog, nil }}
}

func TestAccessRefusalFallsBackToTheEnglishGenericWhenTheSessionLanguageFails(t *testing.T) {
	messages := refusalMessagesFrom(
		t,
		`[{"id":"access.refusal.generic","other":"`+accessGenericEN+`"}]`,
		`[{"id":"access.refusal.generic","other":"{{ . 1 }}"},{"id":"access.refusal.identity_unlinked","other":"{{ . 1 }}"}]`,
	)
	got, err := accessRefusalText(messages, i18n.French, msgAccessRefusalIdentityUnlinked)
	if err != nil {
		t.Fatalf("no reason rendered, want the english generic: %v", err)
	}
	if got != accessGenericEN {
		t.Fatalf("reason = %q, want the english generic %q", got, accessGenericEN)
	}
}

func TestAccessRefusalFallsBackToTheGenericWhenTheTextIsBlank(t *testing.T) {
	messages := refusalMessagesFrom(
		t,
		`[{"id":"access.refusal.generic","other":"`+accessGenericEN+`"}]`,
		`[{"id":"access.refusal.generic","other":"`+accessGenericFR+`"},{"id":"access.refusal.identity_unlinked","other":"   "}]`,
	)
	got, err := accessRefusalText(messages, i18n.French, msgAccessRefusalIdentityUnlinked)
	if err != nil || got != accessGenericFR {
		t.Fatalf("a blank text gave %q, %v, want the french generic %q", got, err, accessGenericFR)
	}
}

func TestAccessRefusalIsNotConvertedWhenNoReasonRenders(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue", Person: "sam", Language: "en"}}, nil)
	linkedGateway(t, st, "member")
	h := chatHub(t, st)
	h.messages = refusalMessagesFrom(t, `[]`, `[]`)
	refusal := &accessDeniedError{Refusal: authz.Refusal{Kind: authz.RefusalOtherPerson, Session: "revue", Owner: "sam", Principal: linkedChatIdentity, Person: "alex"}}
	got := h.accessRefused(contracts.WithPrincipal(context.Background(), linkedChatIdentity), "revue", refusal)
	if _, converted := errors.AsType[refusedAccessError](got); converted || !errors.Is(got, refusal) {
		t.Fatalf("with no reason rendered the refusal came back as %v, want the original cause kept", got)
	}
	reason := got.Error()
	for _, named := range []string{"sam", "alex", linkedChatIdentity, "revue"} {
		if strings.Contains(reason, named) {
			t.Fatalf("the text shown to the gateway names %q: %q", named, reason)
		}
	}
	if reason != accessUnavailableEN {
		t.Fatalf("reason = %q, want %q", reason, accessUnavailableEN)
	}
}

type localeEntry struct {
	ID    string `json:"id"`
	Other string `json:"other"`
}

func localeEntries(t *testing.T, file string) []localeEntry {
	t.Helper()
	raw, err := fs.ReadFile(hostLocaleSource(t), file)
	if err != nil {
		t.Fatal(err)
	}
	var entries []localeEntry
	if err := json.Unmarshal(raw, &entries); err != nil {
		t.Fatal(err)
	}
	return entries
}

func TestAccessRefusalTextsHaveAReadableLength(t *testing.T) {
	for _, file := range []string{"en.json", "fr.json"} {
		found := 0
		for _, entry := range localeEntries(t, file) {
			if !strings.HasPrefix(entry.ID, "access.refusal.") {
				continue
			}
			found++
			if n := utf8.RuneCountInString(entry.Other); n < 1 || n > 1000 {
				t.Errorf("%s in %s has %d runes, want from 1 to 1000", entry.ID, file, n)
			}
		}
		if found == 0 {
			t.Fatalf("%s declares no access.refusal text", file)
		}
	}
}
