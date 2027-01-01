package agentcmd_test

import (
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

const (
	opsGroup      = "g-ops"
	readersGroup  = "g-readers"
	otherGroup    = "g-other"
	memberScope   = "sessions and commands"
	viewerScope   = "read only"
	ownerScope    = "every request"
	operatorScope = "their own requests and those naming no one, except those only the owner may answer"
	opsName       = "Ops"
	readersName   = "Readers"
)

func standingWithGroups(groups ...gateway.BotGroup) gateway.BotStanding {
	standing := fullStanding()
	standing.Groups = groups
	return standing
}

func opsAndReaders() []gateway.BotGroup {
	return []gateway.BotGroup{{ID: readersGroup, Name: readersName}, {ID: opsGroup, Name: opsName}}
}

func accessOf(t *testing.T, opened *desk) map[string]any {
	t.Helper()
	return childOf(t, showJSON(t, opened, "bot", "show", "--name", rin, "--gateway", runningGateway, "--json"), "access")
}

func textsOf(t *testing.T, value any) []string {
	t.Helper()
	items, isList := value.([]any)
	if !isList {
		t.Fatalf("%v is not a list", value)
	}
	texts := make([]string, 0, len(items))
	for _, item := range items {
		text, isText := item.(string)
		if !isText {
			t.Fatalf("%v is not a text", item)
		}
		texts = append(texts, text)
	}
	return texts
}

func approversOf(t *testing.T, opened *desk) []map[string]any {
	t.Helper()
	listed := accessOf(t, opened)["approvers"]
	items, isList := listed.([]any)
	if !isList {
		t.Fatalf("approvers = %v, want a list", listed)
	}
	approvers := make([]map[string]any, 0, len(items))
	for _, item := range items {
		approver, isObject := item.(map[string]any)
		if !isObject {
			t.Fatalf("%v is not an approver", item)
		}
		approvers = append(approvers, approver)
	}
	return approvers
}

func TestBotShowNamesTheLinkedGroupsAndWhatTheyRun(t *testing.T) {
	cases := []struct {
		name     string
		mappings map[string]authz.Role
		roles    []string
		scope    string
	}{
		{"members and viewers", map[string]authz.Role{opsGroup: authz.RoleMember, readersGroup: authz.RoleViewer}, []string{opsName, readersName}, memberScope + ", " + viewerScope},
		{"members only", map[string]authz.Role{opsGroup: authz.RoleMember}, []string{opsName}, memberScope},
		{"viewers only", map[string]authz.Role{readersGroup: authz.RoleViewer}, []string{readersName}, viewerScope},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opened := deskWithRin(t, runningGateway)
			opened.platform = &fakeDesk{standing: standingWithGroups(opsAndReaders()...)}
			opened.mappings = tc.mappings
			access := accessOf(t, opened)
			if roles := textsOf(t, access["roles"]); !slices.Equal(roles, tc.roles) {
				t.Fatalf("roles = %v, want %v", roles, tc.roles)
			}
			if access["rolesScope"] != tc.scope {
				t.Fatalf("rolesScope = %v, want %q", access["rolesScope"], tc.scope)
			}
		})
	}
}

func TestBotShowOmitsRolesTheGatewayDoesNotName(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	opened.platform = &fakeDesk{standing: standingWithGroups(gateway.BotGroup{ID: opsGroup})}
	opened.mappings = map[string]authz.Role{opsGroup: authz.RoleMember}
	access := accessOf(t, opened)
	if _, found := access["roles"]; found {
		t.Fatalf("roles = %v, want it omitted", access["roles"])
	}
	if _, found := access["rolesScope"]; found {
		t.Fatalf("rolesScope = %v, want it omitted", access["rolesScope"])
	}
}

func TestBotShowOmitsNamedGroupsNoRoleIsGivenTo(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	opened.platform = &fakeDesk{standing: standingWithGroups(gateway.BotGroup{ID: otherGroup, Name: "Other"})}
	opened.mappings = map[string]authz.Role{opsGroup: authz.RoleMember}
	if _, found := accessOf(t, opened)["roles"]; found {
		t.Fatal("a named group with no role is listed")
	}
}

func TestBotShowOmitsRolesWhenNoGroupIsLinked(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	opened.platform = &fakeDesk{standing: standingWithGroups()}
	opened.mappings = map[string]authz.Role{opsGroup: authz.RoleMember}
	access := accessOf(t, opened)
	if _, found := access["roles"]; found {
		t.Fatal("roles are listed with no group on the platform")
	}
	if _, found := access["rolesScope"]; found {
		t.Fatal("rolesScope is listed with no role")
	}
}

func TestBotShowOmitsRolesWhenThePlatformIsUnreadable(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	opened.platform = &fakeDesk{err: errPlatformDown}
	opened.mappings = map[string]authz.Role{opsGroup: authz.RoleMember}
	shown := showJSON(t, opened, "bot", "show", "--name", rin, "--gateway", runningGateway, "--json")
	if shown["partial"] != true {
		t.Fatalf("partial = %v, want true", shown["partial"])
	}
	if _, found := childOf(t, shown, "access")["roles"]; found {
		t.Fatal("roles are listed from an unreadable platform")
	}
}

func TestBotShowOmitsRolesWhenTheMappingsAreUnreadable(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	opened.platform = &fakeDesk{standing: standingWithGroups(opsAndReaders()...)}
	opened.mappingsErr = errPlatformDown
	shown := showJSON(t, opened, "bot", "show", "--name", rin, "--gateway", runningGateway, "--json")
	if _, found := childOf(t, shown, "access")["roles"]; found {
		t.Fatal("roles are listed without the mappings")
	}
	if shown["partial"] != false {
		t.Fatalf("partial = %v, want false", shown["partial"])
	}
}

func TestBotShowListsTheApproversOwnersFirstThenByName(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	opened.approvers = []authz.Approver{
		{Person: "sam", Name: "Sam", Holder: authz.Human(authz.RoleOperator)},
		{Person: "local", Name: "Alex", Holder: authz.Human(authz.RoleOwner)},
		{Person: "ana", Name: "Ana", Holder: authz.Human(authz.RoleOperator)},
	}
	approvers := approversOf(t, opened)
	want := []struct{ name, scope string }{{"Alex", ownerScope}, {"Ana", operatorScope}, {"Sam", operatorScope}}
	if len(approvers) != len(want) {
		t.Fatalf("approvers = %v, want %v", approvers, want)
	}
	for index := range want {
		if approvers[index]["name"] != want[index].name || approvers[index]["scope"] != want[index].scope {
			t.Fatalf("approver %d = %v, want %v", index, approvers[index], want[index])
		}
	}
}

func TestBotShowListsTheApproversWithoutAGateway(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	opened.approvers = []authz.Approver{{Person: "local", Name: "Alex", Holder: authz.Human(authz.RoleOwner)}}
	if approvers := approversOf(t, opened); len(approvers) != 1 {
		t.Fatalf("approvers = %v, want the owner", approvers)
	}
}

func TestBotShowOmitsApproversWhenThePeopleAreUnreadable(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	opened.approvers = []authz.Approver{{Person: "local", Name: "Alex", Holder: authz.Human(authz.RoleOwner)}}
	opened.approversErr = errPlatformDown
	if _, found := accessOf(t, opened)["approvers"]; found {
		t.Fatal("approvers are listed without the people")
	}
}
