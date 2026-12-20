package host

import (
	"context"
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestOrgVerbsAreDecidedByTheirLeafThroughTheHub(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue"}}, map[string]string{"chat:1": "owner", "chat:2": "operator", "chat:3": "member", "chat:4": "viewer"})
	h := authzHubOver(t, st, productionRegistry(t))
	for _, tc := range []struct {
		name    string
		who     string
		args    []string
		refused bool
	}{
		{"a viewer joins an organisation by its invitation", "chat:4", []string{"org", "join", "token"}, false},
		{"a viewer leaves an organisation", "chat:4", []string{"org", "leave", "acme"}, false},
		{"a viewer lists the members", "chat:4", []string{"org", "members", "acme"}, false},
		{"a viewer reads the usage", "chat:4", []string{"org", "usage", "acme"}, false},
		{"a viewer cannot create an organisation", "chat:4", []string{"org", "create", "acme"}, true},
		{"a viewer cannot invite", "chat:4", []string{"org", "invite", "acme"}, true},
		{"a viewer cannot remove a member", "chat:4", []string{"org", "remove", "acme", "sam"}, true},
		{"a member creates an organisation", "chat:3", []string{"org", "create", "acme"}, false},
		{"a member invites", "chat:3", []string{"org", "invite", "acme"}, false},
		{"a member removes a member", "chat:3", []string{"org", "remove", "acme", "sam"}, false},
		{"an operator creates an organisation", "chat:2", []string{"org", "create", "acme"}, false},
		{"an owner removes a member", "chat:1", []string{"org", "remove", "acme", "sam"}, false},
		{"an agent cannot join an organisation", "session:revue", []string{"org", "join", "token"}, true},
		{"an agent cannot leave an organisation", "session:revue", []string{"org", "leave", "acme"}, true},
		{"an agent cannot list the members", "session:revue", []string{"org", "members", "acme"}, true},
		{"an agent cannot read the usage", "session:revue", []string{"org", "usage", "acme"}, true},
		{"an agent cannot create an organisation", "session:revue", []string{"org", "create", "acme"}, true},
	} {
		ctx := contracts.WithPrincipal(context.Background(), tc.who)
		if strings.HasPrefix(tc.who, "session:") {
			ctx = withSessionPrincipal(context.Background(), strings.TrimPrefix(tc.who, "session:"))
		}
		_, err := h.authorize(ctx, tc.args)
		if refused := err != nil; refused != tc.refused {
			t.Errorf("%s: refused = %v (%v), want %v", tc.name, refused, err, tc.refused)
		}
	}
}

func TestOrgLeavesAreTheOwnMembershipLeaves(t *testing.T) {
	reg := productionRegistry(t)
	for _, verb := range [][]string{{"org", "join"}, {"org", "leave"}} {
		checkOwnMembershipFacts(t, verb, mountedFacts(t, reg, verb))
	}
	for _, verb := range [][]string{{"org", "create"}, {"org", "invite"}, {"org", "remove"}} {
		checkActingOnOrganisationFacts(t, verb, mountedFacts(t, reg, verb))
	}
}

func mountedFacts(t *testing.T, reg *cli.Registry, verb []string) contracts.Facts {
	t.Helper()
	facts, ok := reg.Index().Mounted(verb)
	if !ok {
		t.Fatalf("%v is not mounted", verb)
	}
	return facts
}

func checkOwnMembershipFacts(t *testing.T, verb []string, facts contracts.Facts) {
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

func checkActingOnOrganisationFacts(t *testing.T, verb []string, facts contracts.Facts) {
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
	for _, verb := range [][]string{{"org", "create"}, {"org", "invite"}, {"org", "join"}, {"org", "leave"}, {"org", "members"}, {"org", "remove"}, {"org", "usage"}} {
		facts, ok := reg.Index().Mounted(verb)
		if !ok {
			t.Fatalf("%v is not mounted", verb)
		}
		if facts.Sessions != contracts.SessionNever || facts.Stewards != contracts.SessionNever {
			t.Errorf("%v sessions = %v, stewards = %v, want never for both", verb, facts.Sessions, facts.Stewards)
		}
	}
}

func TestOrgVerbsAreNotHumanDecidedAndAreAnnounced(t *testing.T) {
	reg := productionRegistry(t)
	for _, verb := range []string{"org create", "org invite", "org join", "org leave", "org members", "org remove", "org usage"} {
		if approval.RequiresHuman(approval.Request{Tool: "Bash", Subject: "herrscher " + verb}, reg.Index()) {
			t.Errorf("%q requires a human confirmation, want none", verb)
		}
		facts, ok := reg.Index().Mounted(strings.Fields(verb))
		if !ok {
			t.Fatalf("%q is not mounted", verb)
		}
		if !facts.Announced {
			t.Errorf("%q is not announced: a session never runs it, so the announcement stays on", verb)
		}
	}
}

func TestOrgVerbsAreNeverForSessionsAndNeverEscalated(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "lead"}}, map[string]string{authz.SessionPrefix + "lead": "steward"})
	h := authzHubOver(t, st, productionRegistry(t))
	for _, who := range []string{"revue", "lead"} {
		for _, args := range [][]string{{"org", "create", "acme"}, {"org", "invite", "acme"}, {"org", "join", "token"}, {"org", "leave", "acme"}, {"org", "members", "acme"}, {"org", "remove", "acme", "sam"}, {"org", "usage", "acme"}} {
			_, err := h.authorize(withSessionPrincipal(context.Background(), who), args)
			refusal, typed := errors.AsType[*accessDeniedError](err)
			if !typed || refusal.Refusal.Kind != authz.RefusalNeverForSession {
				t.Errorf("session %s on %v: err = %v, want a never-for-session refusal, not an escalation", who, args, err)
			}
		}
	}
}

func TestOrgLeavesKeepTheNativeDefaults(t *testing.T) {
	reg := productionRegistry(t)
	for _, verb := range [][]string{{"org", "create"}, {"org", "invite"}, {"org", "join"}, {"org", "members"}, {"org", "leave"}, {"org", "remove"}, {"org", "usage"}} {
		facts := mountedFacts(t, reg, verb)
		if facts.Daemon != contracts.DaemonNone || facts.StateLocked || facts.Plugins || facts.Tool || facts.Core {
			t.Errorf("%v: daemon %v, state-locked %v, plugins %v, tool %v, core %v: want local routing and no plugin or tool flag", verb, facts.Daemon, facts.StateLocked, facts.Plugins, facts.Tool, facts.Core)
		}
		if facts.Reach.All() || facts.Reach.Allows("plugin", "other") || !facts.Reach.Allows("plugin", "plugin") {
			t.Errorf("%v reach = %+v, want the owning plugin alone", verb, facts.Reach)
		}
		if !facts.Reconciled || !facts.Announced {
			t.Errorf("%v: reconciled %v, announced %v: want both on", verb, facts.Reconciled, facts.Announced)
		}
		if facts.Bound != contracts.DefaultBound {
			t.Errorf("%v bound = %v, want the default bound %v", verb, facts.Bound, contracts.DefaultBound)
		}
	}
}
