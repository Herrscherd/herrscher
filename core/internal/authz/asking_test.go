package authz

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestAContributedWriteAsksAHumanAndNeverWidensItsRule(t *testing.T) {
	verb := Verb{Path: []string{"acme", "publish"}, Contributed: true, Rule: Rule{
		Role: contracts.RoleViewer, Level: contracts.LevelWrite, Sessions: contracts.SessionAll, Stewards: contracts.SessionNever,
	}}
	asked := verb.AskingToWrite().Rule
	if asked.Role != contracts.RoleOperator || asked.Sessions != contracts.SessionAsks || asked.Stewards != contracts.SessionNever {
		t.Fatalf("rule = %+v, want an operator, a session that asks and a steward still refused", asked)
	}
	verb.Rule.Role = contracts.RoleOwner
	if owned := verb.AskingToWrite().Rule.Role; owned != contracts.RoleOwner {
		t.Fatalf("role = %v, want the owner kept", owned)
	}
}

func TestAReadAndAVerbOfTheHostKeepTheirRule(t *testing.T) {
	read := Verb{Path: []string{"acme", "read"}, Contributed: true, Rule: Rule{Role: contracts.RoleViewer, Level: contracts.LevelRead, Sessions: contracts.SessionAll}}
	own := Verb{Path: []string{"task", "add"}, Rule: Rule{Role: contracts.RoleViewer, Level: contracts.LevelWrite, Sessions: contracts.SessionAll}}
	for _, verb := range []Verb{read, own} {
		if got := verb.AskingToWrite(); got.Rule != verb.Rule {
			t.Fatalf("%v: rule = %+v, want %+v", verb.Path, got.Rule, verb.Rule)
		}
	}
}
