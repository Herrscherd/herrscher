package mcpcmd_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpweight"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func weightedProbe(context.Context, mcp.Server) mcpweight.Result {
	return mcpweight.Result{Name: "docs", Transport: "stdio", Measured: true, Tools: 3, Bytes: 120, Tokens: 40}
}

func TestMCPEnableForAgentAddsTheServerToItsSet(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", false)})
	store := desk.store
	desk.addDocs(t)
	if _, err := desk.run(t, "enable", args{"name": "docs", "agent": "builder"}); err != nil {
		t.Fatal(err)
	}
	agentUses, _ := store.MCPUseSnapshot()
	if !slices.Contains(agentUses["builder"], "docs") {
		t.Fatalf("agent sets = %v, want docs in the set of builder", agentUses)
	}
}

func TestMCPDisableForAgentRemovesTheServerFromItsSet(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", false)})
	store := desk.store
	desk.addDocs(t)
	if _, err := desk.run(t, "enable", args{"name": "docs", "agent": "builder"}); err != nil {
		t.Fatal(err)
	}
	if _, err := desk.run(t, "disable", args{"name": "docs", "agent": "builder"}); err != nil {
		t.Fatal(err)
	}
	agentUses, _ := store.MCPUseSnapshot()
	if slices.Contains(agentUses["builder"], "docs") {
		t.Fatalf("agent sets = %v, want docs removed from builder", agentUses)
	}
}

func TestMCPUseForAnUnknownAgentIsRefused(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", false)})
	desk.addDocs(t)
	_, err := desk.run(t, "enable", args{"name": "docs", "agent": "ghost"})
	if err == nil {
		t.Fatal("enable for an unknown agent must fail")
	}
}

func TestMCPUseNamingTwoScopesIsRefusedAndChangesNothing(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", false)})
	store := desk.store
	desk.addDocs(t)
	if _, err := desk.run(t, "enable", args{"name": "docs", "agent": "builder", "default": "true"}); err == nil {
		t.Fatal("enable naming an agent and the default set must fail")
	}
	agentUses, defaults := store.MCPUseSnapshot()
	if len(agentUses) != 0 || len(defaults) != 0 {
		t.Fatalf("sets = %v / %v, want nothing changed", agentUses, defaults)
	}
}

func TestMCPEnableForAgentRegeneratesTheLiveSessions(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", false)})
	desk.addDocs(t)
	if _, err := desk.run(t, "enable", args{"name": "docs", "agent": "builder"}); err != nil {
		t.Fatal(err)
	}
	if desk.sessions.changes != 1 {
		t.Fatalf("regenerations = %d, want the sessions of the agent regenerated once", desk.sessions.changes)
	}
}

func TestMCPEnableDefaultRegeneratesTheLiveSessions(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", false)})
	desk.addDocs(t)
	if _, err := desk.run(t, "enable", args{"name": "docs", "default": "true"}); err != nil {
		t.Fatal(err)
	}
	if desk.sessions.changes != 1 {
		t.Fatalf("regenerations = %d, want the default set change regenerated once", desk.sessions.changes)
	}
}

func TestMCPEnableDefaultAddsTheServerToTheDefaultSet(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", false)})
	store := desk.store
	desk.addDocs(t)
	if _, err := desk.run(t, "enable", args{"name": "docs", "default": "true"}); err != nil {
		t.Fatal(err)
	}
	_, defaults := store.MCPUseSnapshot()
	if !slices.Contains(defaults, "docs") {
		t.Fatalf("default set = %v, want docs", defaults)
	}
}

func TestMCPDisableForSessionCutsTheServerAndRegeneratesTheSession(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", false)})
	store := desk.store
	desk.addDocs(t)
	if err := store.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "s1"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := desk.run(t, "disable", args{"name": "docs", "session": "s1"}); err != nil {
		t.Fatal(err)
	}
	sess, _ := store.FindSession("s1")
	if !slices.Contains(sess.MCPOff, "docs") {
		t.Fatalf("session cuts = %v, want docs cut", sess.MCPOff)
	}
	if desk.sessions.changes != 1 {
		t.Fatalf("regenerations = %d, want one regeneration of s1", desk.sessions.changes)
	}
}

func TestMCPUseReportsThatTheSessionsCouldNotFollow(t *testing.T) {
	errStuck := errors.New("regeneration refused")
	for name, target := range map[string]args{
		"agent":   {"name": "docs", "agent": "builder"},
		"default": {"name": "docs", "default": "true"},
		"session": {"name": "docs", "session": "s1"},
	} {
		t.Run(name, func(t *testing.T) {
			desk := newDesk(t, setup{probe: answering("", false), refusal: errStuck})
			desk.addDocs(t)
			if err := desk.store.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "s1"}, nil); err != nil {
				t.Fatal(err)
			}
			if _, err := desk.run(t, "disable", target); !errors.Is(err, errStuck) {
				t.Fatalf("disable = %v, want the failure of the sessions reported", err)
			}
		})
	}
}

func TestMCPSessionUseOfAnUnknownSessionIsRefused(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", false)})
	desk.addDocs(t)
	if _, err := desk.run(t, "disable", args{"name": "docs", "session": "ghost"}); err == nil {
		t.Fatal("cut for an unknown session must fail")
	}
	if desk.sessions.changes != 0 {
		t.Fatalf("regenerations = %d, want none for an unknown session", desk.sessions.changes)
	}
}

func TestMCPRestartRecordsTheWeightOfAMeasuredServer(t *testing.T) {
	desk := newDesk(t, setup{probe: weightedProbe})
	store := desk.store
	desk.addDocs(t)
	if _, err := desk.run(t, "restart", args{"name": "docs"}); err != nil {
		t.Fatal(err)
	}
	got, _ := store.FindMCPServer("docs")
	if got.Weight == nil || got.Weight.Tools != 3 || got.Weight.Bytes != 120 || got.Weight.Tokens != 40 {
		t.Fatalf("weight = %+v, want 3 tools, 120 bytes, 40 tokens", got.Weight)
	}
}

func TestMCPListShowsWeightAndUse(t *testing.T) {
	desk := newDesk(t, setup{probe: weightedProbe})
	desk.addDocs(t)
	list, err := desk.run(t, "list", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(list, "not measured yet") {
		t.Fatalf("list = %q, want the weight shown as not measured before a restart", list)
	}
	if _, err = desk.run(t, "restart", args{"name": "docs"}); err != nil {
		t.Fatal(err)
	}
	if _, err = desk.run(t, "enable", args{"name": "docs", "agent": "builder"}); err != nil {
		t.Fatal(err)
	}
	if _, err = desk.run(t, "enable", args{"name": "docs", "default": "true"}); err != nil {
		t.Fatal(err)
	}
	list, err = desk.run(t, "list", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"3 tools, 120 bytes, 40 tokens", "agents: builder", "default: sessions without agent"} {
		if !strings.Contains(list, want) {
			t.Fatalf("list = %q, want %q", list, want)
		}
	}
}
