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
	r := stubRoster{agents: []contracts.AgentInfo{{Name: "codex", Backend: "codex", Tags: []string{"refactor", "tests"}}}}
	got := delegationBlock(testLogger(), r, i18n.English)
	for _, want := range []string{"<delegation>", "⟢ delegate:", "⟢ route:", "codex", "refactor"} {
		if !strings.Contains(got, want) {
			t.Fatalf("delegation block missing %q in:\n%s", want, got)
		}
	}
}

func TestDelegationBlockIsEmptyWithoutRoster(t *testing.T) {
	if got := delegationBlock(testLogger(), nil, i18n.English); got != "" {
		t.Fatalf("nil roster must write no block, got %q", got)
	}
}

func TestDelegationBlockIsEmptyForAnEmptyRoster(t *testing.T) {
	if got := delegationBlock(testLogger(), stubRoster{}, i18n.English); got != "" {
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
	}{
		{i18n.English, "worker-models of agent codex, line 2: expected role=model", "  - codex (backend: codex)\n    worker roles of codex are unavailable, so a delegation to them is refused: worker-models of agent codex, line 2: expected role=model\n"},
		{i18n.French, "worker-models de l'agent codex, ligne 2 : attendu rôle=modèle", "  - codex (backend: codex)\n    les rôles de worker de codex sont indisponibles, une délégation vers eux est refusée : worker-models de l'agent codex, ligne 2 : attendu rôle=modèle\n"},
	}
	for _, tc := range cases {
		r := rolesRoster{
			stubRoster: stubRoster{agents: []contracts.AgentInfo{{Name: "codex", Backend: "codex"}, {Name: "scout", Backend: "claude"}}},
			unreadable: map[string]string{"codex": tc.cause},
		}
		got := delegationBlock(testLogger(), r, tc.lang)
		if !strings.Contains(got, tc.want) {
			t.Fatalf("%s block misses the warning under its agent:\nwant %q\nin:\n%s", tc.lang, tc.want, got)
		}
		if !strings.Contains(got, "  - scout (backend: claude)\n") {
			t.Fatalf("%s block drops the healthy agent:\n%s", tc.lang, got)
		}
	}
}

func TestDelegationBlockWithoutUnreadableRolesHasNoWarning(t *testing.T) {
	r := rolesRoster{stubRoster: stubRoster{agents: []contracts.AgentInfo{{Name: "codex", Backend: "codex"}}}}
	if got := delegationBlock(testLogger(), r, i18n.English); strings.Contains(got, "unavailable") {
		t.Fatalf("block warns about roles nobody failed to read:\n%s", got)
	}
}

func TestDelegationBlockReadsTheRosterOnceForRoles(t *testing.T) {
	r := &countingRoster{
		stubRoster: stubRoster{agents: []contracts.AgentInfo{
			{Name: "codex", Backend: "codex"},
			{Name: "codex", Backend: "codex", Role: "summary", Model: "gpt-mini"},
			{Name: "scout", Backend: "claude"},
		}},
	}
	got := delegationBlock(testLogger(), r, i18n.English)
	if r.rosterCalls != 1 {
		t.Fatalf("roster read %d times, want one pass for agents and roles together", r.rosterCalls)
	}
	if !strings.Contains(got, "roles: summary=gpt-mini") {
		t.Fatalf("block misses the role announced by the single pass:\n%s", got)
	}
}

func TestDelegationBlockWithoutRolesIsUnchanged(t *testing.T) {
	agents := []contracts.AgentInfo{{Name: "codex", Backend: "codex", Tags: []string{"refactor"}}}
	plain := delegationBlock(testLogger(), stubRoster{agents: agents}, i18n.English)
	withUnreadableNothing := delegationBlock(testLogger(), rolesRoster{stubRoster: stubRoster{agents: agents}}, i18n.English)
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
		{Name: "codex", Backend: "codex", Summary: "writes code"},
		{Name: "codex", Backend: "codex", Role: "summary", Model: "gpt-mini"},
		{Name: "codex", Backend: "codex", Role: "research", Model: "claude-haiku-5-5"},
		{Name: "scout", Backend: "claude"},
	}}
	got := delegationBlock(testLogger(), r, i18n.English)
	for _, want := range []string{
		"⟢ delegate: <agent>/<role>",
		"⟢ fanout: <agent>/<role>",
		"⟢ route/<role>: <mission>",
		"Use only the roles listed for an agent",
		"  - codex (backend: codex): writes code roles: research=claude-haiku-5-5, summary=gpt-mini\n",
		"  - scout (backend: claude)\n",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("delegation block missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "scout (backend: claude) roles:") {
		t.Fatalf("agent without roles lists roles:\n%s", got)
	}
	if strings.Count(got, "  - codex (backend: codex)") != 1 {
		t.Fatalf("role rows must fold under one agent line:\n%s", got)
	}
}

func TestDelegationBlockRolesNeedARosterThatExposesThem(t *testing.T) {
	r := stubRoster{agents: []contracts.AgentInfo{{Name: "codex", Backend: "codex"}}}
	if got := delegationBlock(testLogger(), r, i18n.English); strings.Contains(got, "<agent>/<role>") {
		t.Fatalf("roster without worker roles announces a role syntax:\n%s", got)
	}
}
