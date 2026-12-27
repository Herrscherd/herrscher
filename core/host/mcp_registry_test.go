package host

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/provision"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/vault"
)

type singleAgent struct {
	name string
	home string
}

func (s singleAgent) Get(name string) (agent.Agent, bool) {
	if name != s.name {
		return agent.Agent{}, false
	}
	return agent.Agent{Name: s.name, Home: s.home}, true
}

func (s singleAgent) List() ([]agent.Agent, error) {
	return []agent.Agent{{Name: s.name, Home: s.home}}, nil
}

func testKeeper(t *testing.T) *mcpregistry.Keeper {
	t.Helper()
	useVaultState(t)
	return mcpregistry.NewKeeper(vault.DefaultDir())
}

func selectRoled(t *testing.T, lang i18n.Language, profiles, role string) (mcpregistry.Selection, error) {
	t.Helper()
	home := t.TempDir()
	if profiles != "" {
		if err := os.WriteFile(filepath.Join(home, "mcp-profiles.json"), []byte(profiles), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	agents := mcpAgents{messages: clitext.NewMessages(), lang: fixedLanguage(lang), agents: singleAgent{name: "roled", home: home}}
	return agents.SelectMCP("roled", role, []mcp.Server{{Name: "keep", Command: "keep-bin"}, {Name: "drop", Command: "drop-bin"}})
}

func TestTheMCPRegistryRefusesAnAgentThatDoesNotExist(t *testing.T) {
	agents := mcpAgents{messages: clitext.NewMessages(), lang: testLanguage(), agents: singleAgent{name: "roled"}}
	_, selecting := agents.SelectMCP("ghost", "", nil)
	for _, err := range []error{agents.Known("ghost"), selecting} {
		unknown, typed := errors.AsType[*UnknownError](err)
		if !typed || unknown.Kind != kindAgent || unknown.Name != "ghost" {
			t.Fatalf("err = %v, want the unknown agent ghost", err)
		}
	}
	if err := agents.Known("roled"); err != nil {
		t.Fatalf("a known agent was refused: %v", err)
	}
}

func TestARoleKeepsOnlyTheMCPServersOfItsProfile(t *testing.T) {
	selected, err := selectRoled(t, i18n.English, `{"worker":["keep"]}`, "worker")
	if err != nil {
		t.Fatal(err)
	}
	if !selected.Applied || selected.Role != "worker" || !slices.Equal(selected.Servers, []string{"keep"}) || !slices.Equal(selected.Kept, []string{"keep"}) || !slices.Equal(selected.Dropped, []string{"drop"}) {
		t.Fatalf("selection = %+v, want keep kept and drop dropped", selected)
	}
}

func TestARoleWithoutAProfileKeepsEveryMCPServer(t *testing.T) {
	selected, err := selectRoled(t, i18n.English, "", "worker")
	if err != nil {
		t.Fatal(err)
	}
	if selected.Applied || len(selected.Servers) != 2 {
		t.Fatalf("selection = %+v, want both servers and no profile applied", selected)
	}
}

func TestADisabledMCPServerIsNeverSelected(t *testing.T) {
	agents := mcpAgents{messages: clitext.NewMessages(), lang: testLanguage(), agents: singleAgent{name: "roled"}}
	selected, err := agents.SelectMCP("roled", "", []mcp.Server{{Name: "alpha", Command: "alpha-bin", Disabled: true}, {Name: "beta", Command: "beta-bin"}, {Name: "gamma", Command: "gamma-bin"}})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(selected.Servers, []string{"beta", "gamma"}) {
		t.Fatalf("servers = %v, want the enabled beta and gamma in name order", selected.Servers)
	}
}

func isProfileError[E error](err error) bool {
	_, typed := errors.AsType[E](err)
	return typed
}

func TestAWrongMCPProfileIsRefusedInTheOperatorsLanguage(t *testing.T) {
	const (
		emptyEN = `the MCP profile of role "worker" of agent "roled" names a server with an empty name`
		emptyFR = `le profil MCP du rôle « worker » de l'agent « roled » nomme un serveur sans nom`
	)
	cases := []struct {
		name     string
		profiles string
		role     string
		typed    func(error) bool
		english  string
		french   string
	}{
		{
			name: "server the registry does not declare", profiles: `{"worker":["ghost"]}`, role: "worker",
			typed:   isProfileError[*agent.UnknownProfileServerError],
			english: `the MCP profile of role "worker" of agent "roled" names server "ghost", which the MCP registry does not declare`,
			french:  `le profil MCP du rôle « worker » de l'agent « roled » nomme le serveur « ghost », que le registre MCP ne déclare pas`,
		},
		{
			name: "role asked that cannot be assigned", profiles: `{"worker":["keep"]}`, role: "lead",
			typed:   isProfileError[*agent.UnassignableRoleError],
			english: `role not assignable: "lead" (accepted roles: worker)`,
			french:  `rôle non assignable : « lead » (rôles acceptés : worker)`,
		},
		{name: "role written that cannot be assigned", profiles: `{"lead":["keep"]}`, role: "worker", typed: isProfileError[*agent.UnassignableRoleError]},
		{name: "null entry", profiles: `{"worker":null}`, role: "worker", typed: isProfileError[*agent.NullProfileEntryError]},
		{name: "null server", profiles: `{"worker":[null]}`, role: "worker", typed: isProfileError[*agent.EmptyProfileServerError], english: emptyEN, french: emptyFR},
		{name: "empty server", profiles: `{"worker":[""]}`, role: "worker", typed: isProfileError[*agent.EmptyProfileServerError], english: emptyEN, french: emptyFR},
		{name: "blank server", profiles: `{"worker":["  "]}`, role: "worker", typed: isProfileError[*agent.EmptyProfileServerError], english: emptyEN, french: emptyFR},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for lang, want := range map[i18n.Language]string{i18n.English: tc.english, i18n.French: tc.french} {
				_, err := selectRoled(t, lang, tc.profiles, tc.role)
				if err == nil || !tc.typed(err) {
					t.Fatalf("%s: err = %v (%T), want the typed refusal", lang, err, err)
				}
				if !strings.Contains(err.Error(), want) {
					t.Fatalf("%s: err = %q, want %q", lang, err, want)
				}
			}
		})
	}
}

func TestARoleOfAnEmptyMCPRegistryIsNotAFault(t *testing.T) {
	agents := mcpAgents{messages: clitext.NewMessages(), lang: testLanguage(), agents: singleAgent{name: "roled", home: t.TempDir()}}
	selected, err := agents.SelectMCP("roled", "worker", nil)
	if err != nil || len(selected.Servers) != 0 {
		t.Fatalf("selection = %+v, %v, want nothing and no error", selected, err)
	}
}

type rollbackRefresher struct{}

func (rollbackRefresher) ChangeMCPUse(context.Context, func() error) error {
	return &provision.RollbackError{
		Cause:    &provision.RefreshError{Session: "s1", Err: &agent.HandEditedError{Path: ".banyan/settings.json"}},
		Rollback: io.ErrUnexpectedEOF,
	}
}

func TestAnMCPChangeThatCouldNotBePutBackSaysSoInTheOperatorsLanguage(t *testing.T) {
	wants := map[i18n.Language][]string{
		i18n.English: {"could not be put back", ".banyan/settings.json", "Putting it back failed too", "unexpected EOF", "turn off and on again"},
		i18n.French:  {"n'a pas pu être réinstallé", ".banyan/settings.json", "La réinstallation a aussi échoué", "unexpected EOF", "désactive puis réactive"},
	}
	for lang, want := range wants {
		sessions := mcpSessions{messages: clitext.NewMessages(), lang: fixedLanguage(lang), refresher: rollbackRefresher{}}
		err := sessions.ChangeMCPUse(t.Context(), func() error { return nil })
		if err == nil {
			t.Fatalf("%s: a failed rollback was reported as a success", lang)
		}
		for _, part := range want {
			if !strings.Contains(err.Error(), part) {
				t.Fatalf("%s: err = %q, want it to say %q", lang, err, part)
			}
		}
	}
}

func TestTheMCPRegistryKnowsTheSessionsTheirOwnersAndTheirTokens(t *testing.T) {
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := store.AddSessionInSlot(state.Session{Name: "lead", ChannelID: "c1", Person: authz.LocalPersonID}, nil); err != nil {
		t.Fatal(err)
	}
	sessions := mcpSessions{messages: clitext.NewMessages(), lang: testLanguage(), store: store, table: newSessionTable(clitext.NewMessages(), nil, nil)}
	if err := sessions.Known("lead"); err != nil {
		t.Fatalf("a known session was refused: %v", err)
	}
	missing, typed := errors.AsType[*NotFoundError](sessions.Known("ghost"))
	if !typed || missing.Kind != kindSession || missing.Name != "ghost" {
		t.Fatalf("unknown session refusal = %v, want the session ghost", missing)
	}
	if person, found := sessions.Person("lead"); !found || person != authz.LocalPersonID {
		t.Fatalf("person of lead = %q, %v, want the local person", person, found)
	}
	if _, found := sessions.Person("ghost"); found {
		t.Fatal("a session that does not exist has an owner")
	}
	token := sessions.table.tokens.Issue("lead")
	if !sessions.HoldsToken(authz.WithCallerToken(t.Context(), token), "lead") {
		t.Fatal("the token of the session was refused")
	}
	if sessions.HoldsToken(authz.WithCallerToken(t.Context(), "forged"), "lead") {
		t.Fatal("a forged token was accepted")
	}
}

func TestASignInWakesOnlyTheTurnsOfItsOwner(t *testing.T) {
	sessions := mcpSessions{table: newSessionTable(clitext.NewMessages(), nil, nil)}
	mine := sessions.table.arrivals.Next(authz.LocalPersonID)
	theirs := sessions.table.arrivals.Next("sam")
	sessions.SignedIn(authz.LocalPersonID)
	select {
	case <-mine:
	default:
		t.Fatal("the owner's turn still waits after the sign in")
	}
	select {
	case <-theirs:
		t.Fatal("the turn of another person was woken")
	default:
	}
}
