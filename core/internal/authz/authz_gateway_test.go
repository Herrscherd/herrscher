package authz

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
)

func TestASessionAgentRunsTheGatewayVerbsItDeclares(t *testing.T) {
	session := SessionPrincipal("lead")
	verbs := []struct {
		path  []string
		level contracts.Level
	}{
		{[]string{"channel", "read"}, contracts.LevelRead},
		{[]string{"user", "dm"}, contracts.LevelSend},
		{[]string{"turn", "quiet"}, contracts.LevelWrite},
	}
	for _, verb := range verbs {
		request := Request{Principal: session, Path: verb.path, Contributed: true, Rule: operatorRuleAt(verb.level, command.SessionAll)}
		if ok, _ := Decide(request, Agent()); !ok {
			t.Fatalf("a session agent may not run %v", verb.path)
		}
	}
}
