package host

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpweight"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func profiledWeight(t *testing.T, profiles string) (singleAgent, *state.State) {
	t.Helper()
	store := weightRegistry(
		t,
		mcp.Record{Name: "keep", Transport: transportStdio, Command: "/nonexistent/keep", Status: mcp.StatusPending},
		mcp.Record{Name: "drop", Transport: transportStdio, Command: "/nonexistent/drop", Status: mcp.StatusPending},
	)
	useFor(t, store, "roled", "keep", "drop")
	home := t.TempDir()
	if profiles != "" {
		if err := os.WriteFile(filepath.Join(home, "mcp-profiles.json"), []byte(profiles), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return singleAgent{name: "roled", home: home}, store
}

func TestMCPWeightRoleDescribesOnlyTheKeptServers(t *testing.T) {
	agents, store := profiledWeight(t, `{"worker": ["keep"]}`)
	out, err := mcpWeightOut(context.Background(), clitext.NewMessages(), testLanguage()(), agents, mcpweight.NewMeasurer(), store, testKeeper(t), mcpWeightRequest{agent: "roled", role: "worker"}, true)
	if err != nil {
		t.Fatal(err)
	}
	var results []mcpweight.Result
	if err := json.Unmarshal([]byte(out), &results); err != nil {
		t.Fatalf("report is not JSON: %v\n%s", err, out)
	}
	if len(results) != 1 || results[0].Name != "keep" {
		t.Fatalf("results = %+v, want only the kept server", results)
	}
}

func TestMCPWeightRoleTextReportNamesKeptAndDroppedServers(t *testing.T) {
	agents, store := profiledWeight(t, `{"worker": ["keep"]}`)
	out, err := mcpWeightOut(context.Background(), clitext.NewMessages(), testLanguage()(), agents, mcpweight.NewMeasurer(), store, testKeeper(t), mcpWeightRequest{agent: "roled", role: "worker"}, false)
	if err != nil {
		t.Fatal(err)
	}
	want := "Profile of role worker: loaded keep, left out drop."
	if !strings.Contains(out, want) {
		t.Fatalf("text report misses %q:\n%s", want, out)
	}
}

func TestMCPWeightRoleWithoutProfileSaysEveryServerIsLoaded(t *testing.T) {
	agents, store := profiledWeight(t, "")
	out, err := mcpWeightOut(context.Background(), clitext.NewMessages(), testLanguage()(), agents, mcpweight.NewMeasurer(), store, testKeeper(t), mcpWeightRequest{agent: "roled", role: "worker"}, false)
	if err != nil {
		t.Fatal(err)
	}
	want := "No profile for role worker: every server is loaded."
	if !strings.Contains(out, want) {
		t.Fatalf("text report misses %q:\n%s", want, out)
	}
	if !strings.Contains(out, "keep") || !strings.Contains(out, "drop") {
		t.Fatalf("a role without profile must measure every server:\n%s", out)
	}
}

func TestMCPWeightWithoutRoleHasNoProfileNote(t *testing.T) {
	agents, store := profiledWeight(t, `{"worker": ["keep"]}`)
	out, err := mcpWeightOut(context.Background(), clitext.NewMessages(), testLanguage()(), agents, mcpweight.NewMeasurer(), store, testKeeper(t), mcpWeightRequest{agent: "roled"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "Profile of role") || strings.Contains(out, "No profile for role") {
		t.Fatalf("a report without role must not talk about profiles:\n%s", out)
	}
}

func TestMCPWeightUnknownProfileServerIsAnError(t *testing.T) {
	agents, store := profiledWeight(t, `{"worker": ["ghost"]}`)
	_, err := mcpWeightOut(context.Background(), clitext.NewMessages(), testLanguage()(), agents, mcpweight.NewMeasurer(), store, testKeeper(t), mcpWeightRequest{agent: "roled", role: "worker"}, false)
	if _, ok := errors.AsType[*agent.UnknownProfileServerError](err); !ok {
		t.Fatalf("error = %v, want the cause UnknownProfileServerError kept reachable", err)
	}
}

func TestMCPWeightUnknownProfileServerIsLocalized(t *testing.T) {
	cases := []struct {
		name string
		lang i18n.Language
		want string
	}{
		{name: "english", lang: i18n.English, want: `the MCP profile of role "worker" of agent "roled" names server "ghost", which the MCP registry does not declare`},
		{name: "french", lang: i18n.French, want: `le profil MCP du rôle « worker » de l'agent « roled » nomme le serveur « ghost », que le registre MCP ne déclare pas`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			agents, store := profiledWeight(t, `{"worker": ["ghost"]}`)
			_, err := mcpWeightOut(context.Background(), clitext.NewMessages(), fixedLanguage(tc.lang)(), agents, mcpweight.NewMeasurer(), store, testKeeper(t), mcpWeightRequest{agent: "roled", role: "worker"}, false)
			if err == nil || err.Error() != tc.want {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
			if _, ok := errors.AsType[*agent.UnknownProfileServerError](err); !ok {
				t.Fatalf("localized error lost its cause: %v", err)
			}
		})
	}
}

func TestMCPWeightRoleNotAssignableIsLocalized(t *testing.T) {
	cases := []struct {
		name string
		lang i18n.Language
		want string
	}{
		{name: "english", lang: i18n.English, want: `role not assignable: "lead" (accepted roles: worker)`},
		{name: "french", lang: i18n.French, want: `rôle non assignable : « lead » (rôles acceptés : worker)`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			agents, store := profiledWeight(t, `{"worker": ["keep"]}`)
			_, err := mcpWeightOut(context.Background(), clitext.NewMessages(), fixedLanguage(tc.lang)(), agents, mcpweight.NewMeasurer(), store, testKeeper(t), mcpWeightRequest{agent: "roled", role: "lead"}, false)
			if err == nil || err.Error() != tc.want {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
			if _, ok := errors.AsType[*agent.UnassignableRoleError](err); !ok {
				t.Fatalf("localized error lost its cause: %v", err)
			}
		})
	}
}

func TestMCPWeightRoleKeyNotAssignableInProfileIsAnError(t *testing.T) {
	agents, store := profiledWeight(t, `{"lead": ["keep"]}`)
	_, err := mcpWeightOut(context.Background(), clitext.NewMessages(), testLanguage()(), agents, mcpweight.NewMeasurer(), store, testKeeper(t), mcpWeightRequest{agent: "roled", role: "worker"}, false)
	if _, ok := errors.AsType[*agent.UnassignableRoleError](err); !ok {
		t.Fatalf("error = %v, want the profile key refused", err)
	}
}

func TestMCPWeightNullProfileEntryIsAnError(t *testing.T) {
	agents, store := profiledWeight(t, `{"worker": null}`)
	_, err := mcpWeightOut(context.Background(), clitext.NewMessages(), testLanguage()(), agents, mcpweight.NewMeasurer(), store, testKeeper(t), mcpWeightRequest{agent: "roled", role: "worker"}, false)
	if _, ok := errors.AsType[*agent.NullProfileEntryError](err); !ok {
		t.Fatalf("error = %v, want the null entry refused", err)
	}
}

func TestMCPWeightEmptyProfileServerIsLocalized(t *testing.T) {
	const english = `the MCP profile of role "worker" of agent "roled" names a server with an empty name`
	const french = `le profil MCP du rôle « worker » de l'agent « roled » nomme un serveur sans nom`
	cases := []struct {
		name string
		lang i18n.Language
		want string
	}{
		{name: "english", lang: i18n.English, want: english},
		{name: "french", lang: i18n.French, want: french},
	}
	for _, tc := range cases {
		for _, profiles := range []string{`{"worker": [null]}`, `{"worker": [""]}`, `{"worker": ["  "]}`} {
			t.Run(tc.name+" "+profiles, func(t *testing.T) {
				agents, store := profiledWeight(t, profiles)
				_, err := mcpWeightOut(context.Background(), clitext.NewMessages(), fixedLanguage(tc.lang)(), agents, mcpweight.NewMeasurer(), store, testKeeper(t), mcpWeightRequest{agent: "roled", role: "worker"}, false)
				if err == nil || err.Error() != tc.want {
					t.Fatalf("error = %v, want %q", err, tc.want)
				}
				if _, ok := errors.AsType[*agent.EmptyProfileServerError](err); !ok {
					t.Fatalf("error %T does not keep the empty server name error", err)
				}
			})
		}
	}
}

func TestMCPWeightRoleWithoutRegistryIsAsWithoutRole(t *testing.T) {
	agents := singleAgent{name: "roled", home: t.TempDir()}
	store := weightRegistry(t)
	withRole, err := mcpWeightOut(context.Background(), clitext.NewMessages(), testLanguage()(), agents, mcpweight.NewMeasurer(), store, testKeeper(t), mcpWeightRequest{agent: "roled", role: "worker"}, true)
	if err != nil {
		t.Fatalf("a role with an empty registry must not fail: %v", err)
	}
	withoutRole, err := mcpWeightOut(context.Background(), clitext.NewMessages(), testLanguage()(), agents, mcpweight.NewMeasurer(), store, testKeeper(t), mcpWeightRequest{agent: "roled"}, true)
	if err != nil {
		t.Fatal(err)
	}
	if withRole != withoutRole || withRole != "[]" {
		t.Fatalf("role report %q, without role %q, want both to be the empty list", withRole, withoutRole)
	}
}

func TestMCPWeightDeepWithRoleMeasuresOnlyTheKeptServers(t *testing.T) {
	agents, store := profiledWeight(t, `{"worker": ["keep"]}`)
	out, err := mcpWeightOut(context.Background(), clitext.NewMessages(), testLanguage()(), agents, mcpweight.NewMeasurer(), store, testKeeper(t), mcpWeightRequest{agent: "roled", role: "worker", deep: true}, true)
	if err != nil {
		t.Fatal(err)
	}
	var results []mcpweight.Result
	if err := json.Unmarshal([]byte(out), &results); err != nil {
		t.Fatalf("report is not JSON: %v\n%s", err, out)
	}
	if len(results) != 1 || results[0].Name != "keep" {
		t.Fatalf("deep results = %+v, want only the kept server", results)
	}
}
