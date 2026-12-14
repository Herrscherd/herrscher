package authz

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestASessionAgentRunsTheGatewayVerbsItDeclares(t *testing.T) {
	session := SessionPrincipal("lead")
	verbs := []struct {
		path   []string
		access contracts.Access
	}{
		{[]string{"channel", "read"}, contracts.Access{Resource: contracts.ResourceConnection, Level: contracts.LevelRead}},
		{[]string{"user", "dm"}, contracts.Access{Resource: contracts.ResourceConnection, Level: contracts.LevelSend}},
		{[]string{"turn", "quiet"}, contracts.Access{Resource: contracts.ResourceConnection, Level: contracts.LevelWrite}},
	}
	for _, verb := range verbs {
		request := Request{Principal: session, Path: verb.path, Contributed: true, Access: &verb.access}
		if ok, _ := Decide(request, RoleAgent); !ok {
			t.Fatalf("a session agent may not run %v", verb.path)
		}
	}
}
