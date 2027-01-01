package host

import (
	"context"
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestSessionCommitAndPushResolvedArgvBindsDeclaredLevelToTheAuthzDecision(t *testing.T) {
	reg := operatorRegistryForTest(t)
	cases := []struct {
		argv  []string
		level contracts.Level
	}{
		{[]string{"session", "commit", "--name=alpha", "--message=change", "--all"}, contracts.LevelWrite},
		{[]string{"session", "push", "--name=alpha"}, contracts.LevelSend},
		{[]string{"session", "revert", "--name=alpha", "--path=tracked.txt", "--hash=" + strings.Repeat("0", 40)}, contracts.LevelWrite},
	}
	for _, tc := range cases {
		t.Run(strings.Join(tc.argv[:2], " "), func(t *testing.T) {
			requireDeclaredLevel(t, reg, tc.argv, tc.level)
			for _, role := range []authz.Holder{authz.Human(authz.RoleOwner), authz.Human(authz.RoleOperator)} {
				requireDecision(t, reg, tc.argv, role, true)
			}
			for _, role := range []authz.Holder{authz.Human(authz.RoleViewer), authz.Human(authz.RoleMember), authz.Agent()} {
				requireDecision(t, reg, tc.argv, role, false)
			}
		})
	}
}

func requireDeclaredLevel(t *testing.T, reg *cli.Registry, argv []string, level contracts.Level) {
	t.Helper()
	path, _, resolved := reg.Index().Resolve(argv)
	if !resolved {
		t.Fatalf("%v resolves to no verb", argv)
	}
	declared := mountedAccess(reg, path...)
	if declared == nil || declared.Resource != nsSession || declared.Level != level {
		t.Fatalf("declared %+v for %v, want session at level %s", declared, path, level)
	}
}

func requireDecision(t *testing.T, reg *cli.Registry, argv []string, holder authz.Holder, admitted bool) {
	t.Helper()
	ctx, roles := contracts.WithPrincipal(context.Background(), "chat:1"), map[string]string{"chat:1": holder.String()}
	if holder == authz.Agent() {
		ctx, roles = authz.WithPrincipal(context.Background(), authz.SessionPrincipal("alpha")), nil
	}
	st := authzState(t, []state.Session{{Name: "alpha"}}, roles)
	_, err := authzHubOver(t, st, reg).door.authorize(ctx, argv)
	if _, refused := errors.AsType[*admission.DeniedError](err); !admitted && !refused {
		t.Fatalf("%s on %v: not an access refusal: %v", holder, argv, err)
	}
	if (err == nil) != admitted {
		t.Fatalf("%s on %v: admitted = %v, want %v: %v", holder, argv, err == nil, admitted, err)
	}
}

func TestTheDeclaredLevelOfEachHostTypeIsReachedAndTheSuperiorIsRefused(t *testing.T) {
	reg := operatorRegistryForTest(t)
	types := []struct {
		name  string
		path  []string
		level contracts.Level
		roles []authz.Holder
	}{
		{"exécutant", []string{"session", "create"}, contracts.LevelWrite, []authz.Holder{authz.Human(authz.RoleOperator), authz.Human(authz.RoleOwner)}},
		{"Banyan", []string{"session", "send"}, contracts.LevelSend, []authz.Holder{authz.Human(authz.RoleMember), authz.Agent()}},
		{"identité pr reply", []string{"session", "pr", "reply"}, contracts.LevelSend, []authz.Holder{authz.Human(authz.RoleMember), authz.Agent()}},
		{"identité issue comment", []string{"session", "issue", "comment"}, contracts.LevelSend, []authz.Holder{authz.Human(authz.RoleMember), authz.Agent()}},
		{"identité pr ready", []string{"session", "pr", "ready"}, contracts.LevelSend, []authz.Holder{authz.Human(authz.RoleMember), authz.Agent()}},
		{"identité pr resolve", []string{"session", "pr", "resolve"}, contracts.LevelSend, []authz.Holder{authz.Human(authz.RoleMember), authz.Agent()}},
		{"identité pr comment-line", []string{"session", "pr", "comment-line"}, contracts.LevelSend, []authz.Holder{authz.Human(authz.RoleMember), authz.Agent()}},
	}
	for _, tc := range types {
		facts, _ := reg.Index().Mounted(tc.path)
		declared := accessOf(facts)
		if declared == nil || declared.Resource != "session" || declared.Level != tc.level {
			t.Fatalf("%s: declared %+v, want session at level %s", tc.name, declared, tc.level)
		}
		for _, role := range tc.roles {
			req := authz.RequestOf(reg.Index().Verb(tc.path))
			req.Principal = authz.Principal{ID: "chat:1"}
			if ok, why := authz.Decide(req, role); !ok {
				t.Fatalf("%s: %s refused the declared level %s: %+v", tc.name, role, tc.level, why)
			}
		}
	}
}

func TestAHostTypeRefusesTheLevelAboveItsDeclarationToTheRolesThatHoldIt(t *testing.T) {
	reg := operatorRegistryForTest(t)
	types := map[string][]string{
		"session send":          {"session", "send"},
		"session pr reply":      {"session", "pr", "reply"},
		"session issue comment": {"session", "issue", "comment"},
	}
	for name, path := range types {
		for _, role := range []authz.Holder{authz.Human(authz.RoleMember), authz.Agent()} {
			req := authz.RequestOf(reg.Index().Verb(path))
			req.Principal = authz.Principal{ID: "chat:1"}
			req.Rule.Level = contracts.LevelAdmin
			if ok, why := authz.Decide(req, role); ok || why.Kind != authz.RefusalNoLevel {
				t.Fatalf("%s: %s ran at administer: ok=%v %+v", name, role, ok, why)
			}
		}
	}
}
