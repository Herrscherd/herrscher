package host

import (
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func TestSessionCommitAndPushReachTheirDeclaredLevelOnTheDaemonRoute(t *testing.T) {
	reg := operatorRegistryForTest(t)
	cases := []struct {
		argv  []string
		level contracts.Level
	}{
		{[]string{"session", "commit", "--name=alpha", "--message=change", "--all"}, contracts.LevelWrite},
		{[]string{"session", "push", "--name=alpha"}, contracts.LevelSend},
	}
	for _, tc := range cases {
		t.Run(strings.Join(tc.argv[:2], " "), func(t *testing.T) {
			path, _, resolved := reg.Resolve(tc.argv)
			if !resolved {
				t.Fatalf("%v resolves to no verb", tc.argv)
			}
			declared := reg.AccessOf(path)
			if declared == nil || declared.Resource != "session" || declared.Level != tc.level {
				t.Fatalf("declared %+v for %v, want session at level %s", declared, path, tc.level)
			}
			for _, role := range []authz.Role{authz.RoleOwner, authz.RoleOperator, authz.RoleSteward} {
				if ok, why := authz.Decide(authz.Request{Principal: authz.Principal{ID: "chat:1"}, Path: path, Access: declared}, role); !ok {
					t.Fatalf("%s refused %v: %+v", role, path, why)
				}
			}
			for _, role := range []authz.Role{authz.RoleViewer, authz.RoleMember, authz.RoleAgent} {
				if ok, why := authz.Decide(authz.Request{Principal: authz.Principal{ID: "chat:1"}, Path: path, Access: declared}, role); ok {
					t.Fatalf("%s ran %v: %+v", role, path, why)
				}
			}
		})
	}
}

func TestTheDeclaredLevelOfEachHostTypeIsReachedAndTheSuperiorIsRefused(t *testing.T) {
	reg := operatorRegistryForTest(t)
	types := []struct {
		name  string
		path  []string
		level contracts.Level
		roles []authz.Role
	}{
		{"exécutant", []string{"session", "create"}, contracts.LevelWrite, []authz.Role{authz.RoleOperator, authz.RoleOwner}},
		{"Banyan", []string{"session", "send"}, contracts.LevelSend, []authz.Role{authz.RoleMember, authz.RoleAgent}},
		{"identité pr reply", []string{"session", "pr", "reply"}, contracts.LevelSend, []authz.Role{authz.RoleMember, authz.RoleAgent}},
		{"identité issue comment", []string{"session", "issue", "comment"}, contracts.LevelSend, []authz.Role{authz.RoleMember, authz.RoleAgent}},
	}
	for _, tc := range types {
		declared := reg.AccessOf(tc.path)
		if declared == nil || declared.Resource != "session" || declared.Level != tc.level {
			t.Fatalf("%s: declared %+v, want session at level %s", tc.name, declared, tc.level)
		}
		for _, role := range tc.roles {
			principal := authz.Principal{ID: "chat:1"}
			if ok, why := authz.Decide(authz.Request{Principal: principal, Path: tc.path, Access: declared}, role); !ok {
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
		declared := reg.AccessOf(path)
		if declared == nil {
			t.Fatalf("%s declares no access", name)
		}
		superior := &contracts.Access{Resource: declared.Resource, Level: contracts.LevelAdmin}
		for _, role := range []authz.Role{authz.RoleMember, authz.RoleAgent} {
			if ok, why := authz.Decide(authz.Request{Principal: authz.Principal{ID: "chat:1"}, Path: path, Access: superior}, role); ok || why.Kind != authz.RefusalNoLevel {
				t.Fatalf("%s: %s ran at administer: ok=%v %+v", name, role, ok, why)
			}
		}
	}
}

func TestADeclaredResourceOpensNoOtherVerb(t *testing.T) {
	reg := operatorRegistryForTest(t)
	declared := reg.AccessOf([]string{"session", "create"})
	if declared == nil {
		t.Fatal("session create declares no access")
	}
	ok, why := authz.Decide(authz.Request{Principal: authz.Principal{ID: "chat:1"}, Path: []string{"session", "send"}, Access: declared}, authz.RoleViewer)
	if ok || why.Kind != authz.RefusalNeedsRole {
		t.Fatalf("a viewer sent into a session on the access of session create: ok=%v %+v", ok, why)
	}
}
