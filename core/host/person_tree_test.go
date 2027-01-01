package host

import (
	"context"
	"errors"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection/relay"
	"github.com/Herrscherd/herrscher/core/internal/organisation/organisationcmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func withPersonFamily(t *testing.T, h *hub) *hub {
	t.Helper()
	if err := mountOrganisations(h.reg, organisationHost{messages: clitext.NewMessages(), lang: fixedLanguage(i18n.English), store: h.st, relay: &relay.Hub{}}); err != nil {
		t.Fatalf("mount the people: %v", err)
	}
	return h
}

func personLeaves() [][]string {
	return [][]string{
		{nsPerson, "add", "sam"},
		{nsPerson, "link", "sam", "chat:9"},
		{nsPerson, "list"},
	}
}

func personChanges() []string { return []string{"add", "link"} }

func TestAnOperatorRunsEveryPersonLeafWhileAMemberAndAViewerRunNone(t *testing.T) {
	st := authzState(t, nil, map[string]string{"chat:1": "owner", "chat:2": "operator", "chat:3": "member", "chat:4": "viewer"})
	h := authzHubOver(t, st, productionRegistry(t))
	for _, args := range personLeaves() {
		checkLeafRoles(t, h, args, []string{"chat:1", "chat:2"}, []string{"chat:3", "chat:4"})
	}
}

func TestEveryPersonLeafRunsWhereItIsCalledAndOnlyItsChangesAreWrites(t *testing.T) {
	reg := productionRegistry(t)
	for _, args := range personLeaves() {
		want := leafRoute{daemon: command.DaemonNone, writes: slices.Contains(personChanges(), args[1])}
		if routing := mountedRoute(t, reg, args[:2]); routing != want {
			t.Fatalf("%v routed as %+v, want %+v", args[:2], routing, want)
		}
	}
}

func TestNeitherASessionNorAStewardRunsAPersonLeafOrPutsItToTheOperator(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "lead"}}, map[string]string{authz.SessionPrefix + "lead": "steward"})
	h := authzHubOver(t, st, productionRegistry(t))
	for _, session := range []string{"revue", "lead"} {
		ctx := authz.WithPrincipal(context.Background(), authz.SessionPrincipal(session))
		for _, args := range personLeaves() {
			if kind, typed := hubRefusal(ctx, h, args); !typed || kind != authz.RefusalNeverForSession {
				t.Fatalf("session %s running %v: refusal = %v, want never-for-session", session, args[:2], kind)
			}
			request := authz.RequestOf(h.reg.Index().Verb(args[:2]))
			request.Principal = authz.SessionPrincipal(session)
			for _, holder := range []authz.Holder{authz.Agent(), authz.Steward()} {
				if authz.Escalable(request, holder) {
					t.Fatalf("a %s session may put %v to the operator", holder, args[:2])
				}
			}
		}
	}
}

func TestACallerWithoutARoleGetsTheRefusalThePersonFamilyDeclares(t *testing.T) {
	h := authzHubOver(t, roleLessInstallWithLinkedHuman(t), productionRegistry(t))
	for _, args := range personLeaves() {
		assertRefusedBeforeRunning(t, h, args, organisationcmd.ErrPersonNeedsOperator)
		if _, err := h.door.authorize(context.Background(), args); !errors.Is(err, organisationcmd.ErrPersonNeedsOperator) {
			t.Fatalf("%v with no identity: err = %v, want organisationcmd.ErrPersonNeedsOperator", args[:2], err)
		}
		if _, err := h.door.authorize(WithLocalOperator(context.Background()), args); err != nil {
			t.Fatalf("the local owner was refused %v on a role-less install: %v", args[:2], err)
		}
	}
}

func TestAChatIdentityWithoutRoleIsToldItsRoleDoesNotAllowAPersonLeaf(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue", Person: "sam"}}, nil)
	unroledGateway(t, st)
	h := withPersonFamily(t, authzHub(t, st))
	_, err := h.Dispatch(contracts.WithPrincipal(context.Background(), linkedChatIdentity), []string{nsPerson, "list"})
	if !errors.Is(err, contracts.ErrAccessRefused) {
		t.Fatalf("the refusal gave %v, want ErrAccessRefused", err)
	}
	if got := err.Error(); got != accessNeedsRoleEN {
		t.Fatalf("reason = %q, want %q", got, accessNeedsRoleEN)
	}
}

func TestARoleLessInstallAdmitsALinkedHumanOnAMountedLeafThatDeclaresNoRoleRefusal(t *testing.T) {
	h := authzHubOver(t, roleLessInstallWithLinkedHuman(t), productionRegistry(t))
	args := []string{"env", "set", "--key", "ACME_TOKEN", "--value", "x"}
	if facts, mounted := h.reg.Index().Mounted(args[:2]); !mounted || facts.RoleRefusal != "" {
		t.Fatalf("env set is not a mounted leaf without a role refusal, the test proves nothing: %+v", facts)
	}
	if _, err := h.door.authorize(contracts.WithPrincipal(context.Background(), "chat:1"), args); err != nil {
		t.Fatalf("a linked human on a role-less install was refused a mounted leaf that declares no role refusal: %v", err)
	}
}

func TestTheHostRefusesToStartWhenAMountedLeafDeclaresAnUnknownRoleRefusal(t *testing.T) {
	reg := cli.NewRegistry(clitext.NewMessages())
	var failures []error
	node := command.Family(
		cli.TreeName("acme", &failures), contracts.RoleOperator,
		command.Leaf(cli.TreeName("list", &failures), contracts.EffectRead, func(context.Context, command.Input) (contracts.Result, error) {
			return contracts.Result{}, nil
		}),
	).RoleRefusal("cli.host.fault.acme_needs_nobody")
	if len(failures) > 0 {
		t.Fatal(errors.Join(failures...))
	}
	if err := reg.MountNative(node); err != nil {
		t.Fatal(err)
	}
	if _, refused := errors.AsType[*admission.UnknownRefusalError](roleRefusals().Check(reg.Index())); !refused {
		t.Fatal("a mounted leaf with an unknown role refusal did not refuse the startup")
	}
	if err := roleRefusals().Check(productionRegistry(t).Index()); err != nil {
		t.Fatalf("the production registry declares an unknown role refusal: %v", err)
	}
}
