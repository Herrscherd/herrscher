package bridge

import (
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

type stubRoster struct{ agents []contracts.AgentInfo }

func (s stubRoster) Agents() []contracts.AgentInfo { return s.agents }

func TestDelegationBlockListsAgentsAndMarkers(t *testing.T) {
	r := stubRoster{agents: []contracts.AgentInfo{{Name: "cedar", Backend: "cedar", Tags: []string{"refactor", "tests"}}}}
	got := delegationBlock(newBridgeMessages(testLogger()), r, i18n.English)
	for _, want := range []string{"<delegation>", "herrscher session delegate", "herrscher session route", "cedar", "refactor"} {
		if !strings.Contains(got, want) {
			t.Fatalf("delegation block missing %q in:\n%s", want, got)
		}
	}
}

func TestDelegationBlockIsEmptyWithoutRoster(t *testing.T) {
	if got := delegationBlock(newBridgeMessages(testLogger()), nil, i18n.English); got != "" {
		t.Fatalf("nil roster must write no block, got %q", got)
	}
}

func TestDelegationBlockIsEmptyForAnEmptyRoster(t *testing.T) {
	if got := delegationBlock(newBridgeMessages(testLogger()), stubRoster{}, i18n.English); got != "" {
		t.Fatalf("empty roster must write no block, got %q", got)
	}
}

type rolesRoster struct {
	stubRoster

	unreadable map[string]string
}

func (r rolesRoster) AgentsAndUnreadableWorkerRoles(_ i18n.Language) ([]contracts.AgentInfo, map[string]string) {
	return r.agents, r.unreadable
}

type countingRoster struct {
	stubRoster

	rosterCalls int
}

func (r *countingRoster) Agents() []contracts.AgentInfo {
	r.rosterCalls++
	return r.stubRoster.Agents()
}

func (r *countingRoster) AgentsAndUnreadableWorkerRoles(_ i18n.Language) ([]contracts.AgentInfo, map[string]string) {
	r.rosterCalls++
	return r.agents, nil
}

func TestDelegationBlockWarnsAboutAnAgentWhoseRolesCannotBeRead(t *testing.T) {
	cases := []struct {
		lang  i18n.Language
		cause string
		want  string
		scout string
	}{
		{i18n.English, "worker-models of agent cedar, line 2: expected role=model", "  - cedar (backend: cedar)\n    worker roles of cedar are unavailable, so a delegation to them is refused: worker-models of agent cedar, line 2: expected role=model\n", "  - scout (backend: banyan)\n"},
		{i18n.French, "worker-models de l'agent cedar, ligne 2 : attendu rôle=modèle", "  - cedar (backend : cedar)\n    les rôles de worker de cedar sont indisponibles, une délégation vers eux est refusée : worker-models de l'agent cedar, ligne 2 : attendu rôle=modèle\n", "  - scout (backend : banyan)\n"},
	}
	for _, tc := range cases {
		r := rolesRoster{
			stubRoster: stubRoster{agents: []contracts.AgentInfo{{Name: "cedar", Backend: "cedar"}, {Name: "scout", Backend: "banyan"}}},
			unreadable: map[string]string{"cedar": tc.cause},
		}
		got := delegationBlock(newBridgeMessages(testLogger()), r, tc.lang)
		if !strings.Contains(got, tc.want) {
			t.Fatalf("%s block misses the warning under its agent:\nwant %q\nin:\n%s", tc.lang, tc.want, got)
		}
		if !strings.Contains(got, tc.scout) {
			t.Fatalf("%s block drops the healthy agent:\n%s", tc.lang, got)
		}
	}
}

func TestDelegationBlockWithoutUnreadableRolesHasNoWarning(t *testing.T) {
	r := rolesRoster{stubRoster: stubRoster{agents: []contracts.AgentInfo{{Name: "cedar", Backend: "cedar"}}}}
	if got := delegationBlock(newBridgeMessages(testLogger()), r, i18n.English); strings.Contains(got, "unavailable") {
		t.Fatalf("block warns about roles nobody failed to read:\n%s", got)
	}
}

func TestDelegationBlockReadsTheRosterOnceForRoles(t *testing.T) {
	r := &countingRoster{
		stubRoster: stubRoster{agents: []contracts.AgentInfo{
			{Name: "cedar", Backend: "cedar"},
			{Name: "cedar", Backend: "cedar", Role: "summary", Model: "gum-mini"},
			{Name: "scout", Backend: "banyan"},
		}},
	}
	got := delegationBlock(newBridgeMessages(testLogger()), r, i18n.English)
	if r.rosterCalls != 1 {
		t.Fatalf("roster read %d times, want one pass for agents and roles together", r.rosterCalls)
	}
	if !strings.Contains(got, "roles: summary=gum-mini") {
		t.Fatalf("block misses the role announced by the single pass:\n%s", got)
	}
}

func TestDelegationBlockWithoutRolesIsUnchanged(t *testing.T) {
	agents := []contracts.AgentInfo{{Name: "cedar", Backend: "cedar", Tags: []string{"refactor"}}}
	plain := delegationBlock(newBridgeMessages(testLogger()), stubRoster{agents: agents}, i18n.English)
	withUnreadableNothing := delegationBlock(newBridgeMessages(testLogger()), rolesRoster{stubRoster: stubRoster{agents: agents}}, i18n.English)
	if plain != withUnreadableNothing {
		t.Fatalf("an agent without worker roles must not change the block:\nplain:\n%s\nwithout roles:\n%s", plain, withUnreadableNothing)
	}
	for _, unwanted := range []string{"roles:", "<agent>/<role>"} {
		if strings.Contains(plain, unwanted) {
			t.Fatalf("block without roles mentions %q:\n%s", unwanted, plain)
		}
	}
}

func TestDelegationBlockAnnouncesRolesWithTheirModels(t *testing.T) {
	r := stubRoster{agents: []contracts.AgentInfo{
		{Name: "cedar", Backend: "cedar", Summary: "writes code"},
		{Name: "cedar", Backend: "cedar", Role: "summary", Model: "gum-mini"},
		{Name: "cedar", Backend: "cedar", Role: "research", Model: "banyan-hazel-5-5"},
		{Name: "scout", Backend: "banyan"},
	}}
	got := delegationBlock(newBridgeMessages(testLogger()), r, i18n.English)
	for _, want := range []string{
		"herrscher session delegate --agent <agent> --task <mission> --role <role>",
		"herrscher session fanout --agent <agent> --role <role> \"<task>\" \"<task>\"",
		"herrscher session route --task <mission> --role <role>",
		"Use only the roles listed for an agent",
		"  - cedar (backend: cedar): writes code roles: research=banyan-hazel-5-5, summary=gum-mini\n",
		"  - scout (backend: banyan)\n",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("delegation block missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "scout (backend: banyan) roles:") {
		t.Fatalf("agent without roles lists roles:\n%s", got)
	}
	if strings.Count(got, "  - cedar (backend: cedar)") != 1 {
		t.Fatalf("role rows must fold under one agent line:\n%s", got)
	}
}

func TestDelegationBlockRolesNeedARosterThatExposesThem(t *testing.T) {
	r := stubRoster{agents: []contracts.AgentInfo{{Name: "cedar", Backend: "cedar"}}}
	if got := delegationBlock(newBridgeMessages(testLogger()), r, i18n.English); strings.Contains(got, "Some agents below list worker roles") {
		t.Fatalf("roster without worker roles announces a role syntax:\n%s", got)
	}
}

func TestDelegationBlockAnnouncesRolesInTheCallerLanguage(t *testing.T) {
	r := stubRoster{agents: []contracts.AgentInfo{
		{Name: "cedar", Backend: "cedar", Role: "research", Model: "banyan-hazel-5-5"},
		{Name: "scout", Backend: "banyan"},
	}}
	got := delegationBlock(newBridgeMessages(testLogger()), r, i18n.French)
	for _, want := range []string{
		"Certains agents ci-dessous listent des rôles de worker",
		"Passez un rôle avec `--role <rôle>`",
		"herrscher session route --task <mission> --role <rôle>",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("French delegation block missing %q in:\n%s", want, got)
		}
	}
}

func TestDelegationBlockSpeaksTheCallerLanguage(t *testing.T) {
	r := stubRoster{agents: []contracts.AgentInfo{{Name: "cedar", Backend: "cedar"}}}
	got := delegationBlock(newBridgeMessages(testLogger()), r, i18n.French)
	for _, want := range []string{"Vous pouvez confier une mission complète à un autre agent", "Agents disponibles :"} {
		if !strings.Contains(got, want) {
			t.Fatalf("French delegation block missing %q in:\n%s", want, got)
		}
	}
}
