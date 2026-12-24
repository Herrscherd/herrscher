package host

import (
	"context"
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func mcpOwnerWrites() [][]string {
	return [][]string{
		{nsMCP, verbMCPAdd, "--name", "docs", "--command", "docs-mcp"},
		{nsMCP, verbMCPRemove, "--name", "docs"},
		{nsMCP, verbMCPRestart, "--name", "docs"},
		{nsMCP, verbMCPImport, "--from", "mcp.json"},
		{nsMCP, verbMCPEnable, "--name", "docs", "--default"},
		{nsMCP, verbMCPDisable, "--name", "docs", "--default"},
		{nsMCP, verbMCPRule, "--name", "docs", "--tool", "search", "--rule", "never"},
	}
}

func mcpHeaderFor(session string) []string {
	return []string{nsMCP, verbMCPHeader, "--session", session, "--name", "docs"}
}

func mcpOperatorLeaves() [][]string {
	return [][]string{
		{nsMCP, verbMCPList},
		{nsMCP, verbMCPConnect, "--name", "docs"},
		{nsMCP, verbWeight, "--agent", "scout"},
	}
}

func mcpRolesHub(t *testing.T) (*hub, *cli.Registry) {
	t.Helper()
	reg := productionRegistry(t)
	st := authzState(t, []state.Session{{Name: "revue"}}, map[string]string{"chat:1": "owner", "chat:2": "operator", "chat:3": "member", "chat:4": "viewer"})
	return authzHubOver(t, st, reg), reg
}

func checkLeafRoles(t *testing.T, h *hub, args, allowed, refused []string) {
	t.Helper()
	for _, principal := range allowed {
		if _, err := h.authorize(contracts.WithPrincipal(context.Background(), principal), args); err != nil {
			t.Fatalf("%s was refused %v through the hub: %v", principal, args[:2], err)
		}
	}
	for _, principal := range refused {
		if kind, typed := hubRefusal(contracts.WithPrincipal(context.Background(), principal), h, args); !typed || kind != authz.RefusalNeedsRole {
			t.Fatalf("%s running %v: refusal = %v, want needs-role", principal, args[:2], kind)
		}
	}
}

func TestOnlyTheOwnerChangesTheMCPRegistryThroughTheMountedLeaves(t *testing.T) {
	h, reg := mcpRolesHub(t)
	for _, args := range mcpOwnerWrites() {
		checkLeafRoles(t, h, args, []string{"chat:1"}, []string{"chat:2", "chat:3", "chat:4"})
		if routing := mountedRoute(t, reg, args[:2]); !routing.writes || routing.daemon != contracts.DaemonIfRunning || routing.stateLocked {
			t.Fatalf("%v routed as %+v, want an unlocked write the daemon runs when it listens", args[:2], routing)
		}
	}
}

func TestAnOperatorReadsConnectsWeighsAndFetchesHeadersButAMemberDoesNot(t *testing.T) {
	h, reg := mcpRolesHub(t)
	for _, args := range append(mcpOperatorLeaves(), mcpHeaderFor("revue")) {
		checkLeafRoles(t, h, args, []string{"chat:1", "chat:2"}, []string{"chat:3", "chat:4"})
	}
	want := map[string]leafRoute{
		verbMCPList:    {daemon: contracts.DaemonIfRunning},
		verbMCPConnect: {daemon: contracts.DaemonIfRunning, writes: true},
		verbMCPHeader:  {daemon: contracts.DaemonIfRunning, writes: true},
		verbWeight:     {daemon: contracts.DaemonRequired, writes: true},
	}
	for verb, route := range want {
		if routing := mountedRoute(t, reg, []string{nsMCP, verb}); routing != route {
			t.Fatalf("mcp %s routed as %+v, want %+v", verb, routing, route)
		}
	}
}

func mcpSessionsHub(t *testing.T) *hub {
	t.Helper()
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "lead"}}, map[string]string{authz.SessionPrefix + "lead": "steward"})
	return authzHubOver(t, st, productionRegistry(t))
}

func TestNoSessionChangesTheMCPRegistryNorAsksTheOperatorForIt(t *testing.T) {
	h := mcpSessionsHub(t)
	for _, session := range []string{"revue", "lead"} {
		for _, args := range append(mcpOwnerWrites(), mcpHeaderFor(session)) {
			if kind, typed := hubRefusal(authz.WithPrincipal(context.Background(), authz.SessionPrincipal(session)), h, args); !typed || kind != authz.RefusalNeverForSession {
				t.Fatalf("session %q running %v: refusal = %v, want never-for-session", session, args[:2], kind)
			}
			request := authz.RequestOf(h.reg.Index().Verb(args[:2]))
			request.Principal = authz.SessionPrincipal(session)
			for _, holder := range []authz.Holder{authz.Agent(), authz.Steward()} {
				if authz.Escalable(request, holder) {
					t.Fatalf("a %v session puts %v to the operator", holder, args[:2])
				}
			}
		}
	}
}

func TestASessionPutsTheOperatorMCPLeavesToTheOperatorWhileAStewardRunsThem(t *testing.T) {
	h := mcpSessionsHub(t)
	for _, args := range mcpOperatorLeaves() {
		if kind, typed := hubRefusal(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("revue")), h, args); !typed || kind != authz.RefusalSessionAlone {
			t.Fatalf("a session running %v: refusal = %v, want session-alone", args[:2], kind)
		}
		request := authz.RequestOf(h.reg.Index().Verb(args[:2]))
		request.Principal = authz.SessionPrincipal("revue")
		if !authz.Escalable(request, authz.Agent()) {
			t.Fatalf("a session's %v is not put to the operator", args[:2])
		}
		admitted, err := h.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("lead")), args)
		if err != nil {
			t.Fatalf("a steward was refused %v through the hub: %v", args[:2], err)
		}
		announced := args[1] != verbMCPList
		if (admitted.session == "lead") != announced {
			t.Fatalf("the steward's %v was admitted as %+v, want announced=%v", args[:2], admitted, announced)
		}
	}
}

func mcpHeaderRefusalIn(t *testing.T, lang i18n.Language, session string) string {
	t.Helper()
	refusal, typed := errors.AsType[*hostRefusalError](nameRefusal(clitext.NewMessages(), errMCPHeaderUnauthenticated, clitext.McpHeaderUnauthenticated, contracts.CodeMCPHeaderUnauthenticated, session))
	if !typed {
		t.Fatal("the refusal of mcp header is not a host refusal")
	}
	return refusal.Phrase(clitext.NewMessages(), lang)
}

func TestTheErrorOfMCPHeaderSpeaksTheLanguageOfTheSessionItsSessionParameterNames(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "lead", Language: "fr"}, {Name: "docs", Language: "fr"}, {Name: "revue"}}, nil)
	reg := cli.NewRegistry(clitext.NewMessages())
	header := mcpHeaderRun(clitext.NewMessages(), st, testKeeper(t), newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil))
	if err := mountMCPFamily(reg, mcpRegistry{}, weighedRunner, header); err != nil {
		t.Fatalf("mountMCPFamily: %v", err)
	}
	localizeCommandErrors(clitext.NewMessages(), clitext.NewMessages(), reg, st, newOperatorLanguage(i18n.English))
	if mcpHeaderRefusalIn(t, i18n.English, "lead") == mcpHeaderRefusalIn(t, i18n.French, "lead") {
		t.Fatal("the french and english refusals of mcp header are identical, the test proves nothing")
	}
	cases := []struct {
		session string
		lang    i18n.Language
	}{
		{session: "lead", lang: i18n.French},
		{session: "revue", lang: i18n.English},
	}
	for _, tc := range cases {
		_, err := reg.Dispatch(context.Background(), mcpHeaderFor(tc.session))
		if want := mcpHeaderRefusalIn(t, tc.lang, tc.session); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("mcp header --session %s --name docs gave %v, want %q in the language of the session it names, not of the server named docs", tc.session, err, want)
		}
	}
}
