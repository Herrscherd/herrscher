package host

import (
	"context"
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	orgMemberGroup = "org-members-group"
	orgViewerGroup = "org-viewers-group"
)

func orgLeafArgv() [][]string {
	return [][]string{
		{nsOrg, verbCreate, "acme"},
		{nsOrg, "invite", "acme"},
		{nsOrg, "join", "token"},
		{nsOrg, "members", "acme"},
		{nsOrg, "leave", "acme"},
		{nsOrg, "remove", "acme", "sam"},
		{nsOrg, "usage", "acme"},
	}
}

func orgLeafNamed(t *testing.T, verb string) []string {
	t.Helper()
	for _, argv := range orgLeafArgv() {
		if argv[1] == verb {
			return argv[:2]
		}
	}
	t.Fatalf("org %s is not in the org leaf table", verb)
	return nil
}

func TestOrgVerbsAreDecidedByTheirLeafThroughTheHub(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "invitee", Guest: true}}, map[string]string{"chat:1": "owner", "chat:2": "operator", "chat:3": "member", "chat:4": "viewer"})
	if err := st.SetRoleMapping(orgMemberGroup, "member"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetRoleMapping(orgViewerGroup, "viewer"); err != nil {
		t.Fatal(err)
	}
	h := authzHubOver(t, st, productionRegistry(t))
	for _, tc := range []struct {
		name    string
		who     string
		groups  []string
		args    []string
		refused bool
	}{
		{"a viewer joins an organisation by its invitation", "chat:4", nil, []string{"org", "join", "token"}, false},
		{"a viewer leaves an organisation", "chat:4", nil, []string{"org", "leave", "acme"}, false},
		{"a viewer lists the members", "chat:4", nil, []string{"org", "members", "acme"}, false},
		{"a viewer reads the usage", "chat:4", nil, []string{"org", "usage", "acme"}, false},
		{"a viewer cannot create an organisation", "chat:4", nil, []string{"org", "create", "acme"}, true},
		{"a viewer cannot invite", "chat:4", nil, []string{"org", "invite", "acme"}, true},
		{"a viewer cannot remove a member", "chat:4", nil, []string{"org", "remove", "acme", "sam"}, true},
		{"a member creates an organisation", "chat:3", nil, []string{"org", "create", "acme"}, false},
		{"a member invites", "chat:3", nil, []string{"org", "invite", "acme"}, false},
		{"a member removes a member", "chat:3", nil, []string{"org", "remove", "acme", "sam"}, false},
		{"an operator creates an organisation", "chat:2", nil, []string{"org", "create", "acme"}, false},
		{"an owner joins an organisation by its invitation", "chat:1", nil, []string{"org", "join", "token"}, false},
		{"an owner leaves an organisation", "chat:1", nil, []string{"org", "leave", "acme"}, false},
		{"an owner lists the members", "chat:1", nil, []string{"org", "members", "acme"}, false},
		{"an owner reads the usage", "chat:1", nil, []string{"org", "usage", "acme"}, false},
		{"an owner removes a member", "chat:1", nil, []string{"org", "remove", "acme", "sam"}, false},
		{"an unlinked identity mapped to a member creates an organisation", "chat:7", []string{orgMemberGroup}, []string{"org", "create", "acme"}, false},
		{"an unlinked identity mapped to a viewer cannot create an organisation", "chat:8", []string{orgViewerGroup}, []string{"org", "create", "acme"}, true},
		{"an agent cannot join an organisation", "session:revue", nil, []string{"org", "join", "token"}, true},
		{"an agent cannot leave an organisation", "session:revue", nil, []string{"org", "leave", "acme"}, true},
		{"an agent cannot list the members", "session:revue", nil, []string{"org", "members", "acme"}, true},
		{"an agent cannot read the usage", "session:revue", nil, []string{"org", "usage", "acme"}, true},
		{"an agent cannot create an organisation", "session:revue", nil, []string{"org", "create", "acme"}, true},
		{"a guest session is judged as its invited viewer and joins an organisation", "session:invitee", nil, []string{"org", "join", "token"}, false},
		{"a guest session is judged as its invited viewer and cannot create an organisation", "session:invitee", nil, []string{"org", "create", "acme"}, true},
	} {
		ctx := contracts.WithPrincipal(context.Background(), tc.who)
		if strings.HasPrefix(tc.who, "session:") {
			ctx = authz.WithPrincipal(context.Background(), authz.SessionPrincipal(strings.TrimPrefix(tc.who, "session:")))
		}
		ctx = contracts.WithPrincipalGroups(ctx, tc.groups)
		_, err := h.door.authorize(ctx, tc.args)
		if refused := err != nil; refused != tc.refused {
			t.Errorf("%s: refused = %v (%v), want %v", tc.name, refused, err, tc.refused)
		}
	}
}

func TestOrgMembershipFactsSplitSelfLeavesFromOrganisationLeaves(t *testing.T) {
	reg := productionRegistry(t)
	for _, verb := range []string{"join", "leave"} {
		checkOwnMembershipFacts(t, orgLeafNamed(t, verb), mountedFacts(t, reg, orgLeafNamed(t, verb)))
	}
	for _, verb := range []string{verbCreate, "invite", "remove"} {
		checkActingOnOrganisationFacts(t, orgLeafNamed(t, verb), mountedFacts(t, reg, orgLeafNamed(t, verb)))
	}
}

func mountedFacts(t *testing.T, reg *cli.Registry, verb []string) command.Facts {
	t.Helper()
	facts, ok := reg.Index().Mounted(verb)
	if !ok {
		t.Fatalf("%v is not mounted", verb)
	}
	return facts
}

func checkOwnMembershipFacts(t *testing.T, verb []string, facts command.Facts) {
	t.Helper()
	if !facts.Self {
		t.Errorf("%v must be a Self leaf: its subject is the caller", verb)
	}
	if facts.Effect != contracts.EffectWrite {
		t.Errorf("%v effect = %v, want write", verb, facts.Effect)
	}
	if facts.Resource != "" {
		t.Errorf("%v resource = %q, want none for an own-membership leaf", verb, facts.Resource)
	}
}

func checkActingOnOrganisationFacts(t *testing.T, verb []string, facts command.Facts) {
	t.Helper()
	if facts.Self {
		t.Errorf("%v must not be a Self leaf: it acts on an organisation another member may own", verb)
	}
	if facts.Resource != contracts.Resource(nsOrg) {
		t.Errorf("%v resource = %q, want %q", verb, facts.Resource, nsOrg)
	}
}

func TestOrgFamilyDeclaresItsSessionsAndItsStewardsOutOfReach(t *testing.T) {
	reg := productionRegistry(t)
	for _, argv := range orgLeafArgv() {
		facts := mountedFacts(t, reg, argv[:2])
		if facts.Sessions != command.SessionNever || facts.Stewards != command.SessionNever {
			t.Errorf("%v sessions = %v, stewards = %v, want never for both", argv[:2], facts.Sessions, facts.Stewards)
		}
	}
}

func TestOrgVerbsAreNotHumanDecidedAndAreAnnounced(t *testing.T) {
	reg := productionRegistry(t)
	for _, argv := range orgLeafArgv() {
		verb := strings.Join(argv[:2], " ")
		if approval.RequiresHuman(approval.Request{Tool: "Bash", Subject: "herrscher " + verb}, reg.Index()) {
			t.Errorf("%q requires a human confirmation, want none", verb)
		}
		facts := mountedFacts(t, reg, argv[:2])
		if !facts.Announced {
			t.Errorf("%q is not announced: a session never runs it, so the announcement stays on", verb)
		}
	}
}

func TestOrgVerbsAreNeverForSessionsAndNeverEscalated(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "lead"}}, map[string]string{authz.SessionPrefix + "lead": "steward"})
	h := authzHubOver(t, st, productionRegistry(t))
	for _, who := range []string{"revue", "lead"} {
		for _, args := range orgLeafArgv() {
			_, err := h.door.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal(who)), args)
			refusal, typed := errors.AsType[*admission.DeniedError](err)
			if !typed || refusal.Refusal.Kind != authz.RefusalNeverForSession {
				t.Errorf("session %s on %v: err = %v, want a never-for-session refusal, not an escalation", who, args, err)
			}
		}
	}
}

func TestOrgLeavesRouteLocallyWithTheDefaultBound(t *testing.T) {
	reg := productionRegistry(t)
	for _, argv := range orgLeafArgv() {
		facts := mountedFacts(t, reg, argv[:2])
		if facts.Daemon != command.DaemonNone || facts.StateLocked || facts.Plugins || facts.Tool || facts.Core {
			t.Errorf("%v: daemon %v, state-locked %v, plugins %v, tool %v, core %v: want local routing and no plugin or tool flag", argv[:2], facts.Daemon, facts.StateLocked, facts.Plugins, facts.Tool, facts.Core)
		}
		if facts.Reach.All() || facts.Reach.Allows("plugin", "other") || !facts.Reach.Allows("plugin", "plugin") {
			t.Errorf("%v reach = %+v, want the owning plugin alone", argv[:2], facts.Reach)
		}
		if !facts.Reconciled || !facts.Announced {
			t.Errorf("%v: reconciled %v, announced %v: want both on", argv[:2], facts.Reconciled, facts.Announced)
		}
		if facts.Bound != command.DefaultBound {
			t.Errorf("%v bound = %v, want the default bound %v", argv[:2], facts.Bound, command.DefaultBound)
		}
	}
}
