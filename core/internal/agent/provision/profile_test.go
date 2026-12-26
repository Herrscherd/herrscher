package provision_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/provision"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/foldertest"
)

func TestProvisionWorkerKeepsOnlyTheWorkerServers(t *testing.T) {
	bench := newBench(t, `{"worker": ["alpha"]}`)
	dir, outcome, err := bench.provisionChild(t, "lead-session")
	if err != nil {
		t.Fatal(err)
	}
	if got := foldertest.ServerNames(t, dir); !slices.Equal(got, []string{"alpha"}) {
		t.Fatalf("worker .mcp.json holds %v, want alpha only", got)
	}
	if selection := outcome.Selection; !selection.Applied || selection.Role != agent.RoleWorker || !slices.Equal(selection.Dropped, []string{"beta"}) {
		t.Fatalf("outcome = %+v, want the worker profile applied", outcome)
	}
}

func TestProvisionAgentResolvesTheRegistryOnce(t *testing.T) {
	bench := newBench(t, `{"worker": ["alpha"]}`)
	resolutions := 0
	bench.needs.Source = countingSource(bench.needs.Source, &resolutions)
	if _, _, err := bench.provisionChild(t, "lead-session"); err != nil {
		t.Fatal(err)
	}
	if resolutions != 1 {
		t.Fatalf("a provisioning pass resolved the MCP registry %d times, want 1", resolutions)
	}
}

func countingSource(source provision.SourceOf, resolutions *int) provision.SourceOf {
	return func(ctx context.Context, scope provision.Scope) agent.MCPSource {
		registry := source(ctx, scope)
		return func() ([]agent.MCPServer, error) {
			*resolutions++
			return registry()
		}
	}
}

func TestProvisionTopLevelSessionKeepsEveryServer(t *testing.T) {
	bench := newBench(t, `{"worker": ["alpha"]}`)
	dir, outcome, err := bench.provisionChild(t, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := foldertest.ServerNames(t, dir); !slices.Equal(got, []string{"alpha", "beta"}) {
		t.Fatalf("top level .mcp.json holds %v, want every server", got)
	}
	if outcome.Selection.Applied {
		t.Fatalf("a top level session has no role: %+v", outcome)
	}
}

func TestProvisionUnknownProfileServerIsNamedInEachLanguage(t *testing.T) {
	cases := []struct {
		name string
		lang i18n.Language
		want string
	}{
		{name: "english", lang: i18n.English, want: `names server "ghost", which the MCP registry does not declare`},
		{name: "french", lang: i18n.French, want: `nomme le serveur « ghost », que le registre MCP ne déclare pas`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bench := newBench(t, `{"worker": ["ghost"]}`)
			bench.needs.Language = speaking(tc.lang)
			dir, _, err := bench.provisionChild(t, "lead-session")
			requireText(t, tc.lang, err, tc.want)
			if _, statErr := os.Stat(filepath.Join(dir, backendfixture.WorkspaceFile)); !os.IsNotExist(statErr) {
				t.Fatalf(".mcp.json written despite the error: %v", statErr)
			}
		})
	}
}

func TestProvisionRejectsAProfileRoleThatIsNotAssignable(t *testing.T) {
	bench := newBench(t, `{"lead": ["alpha"]}`)
	bench.needs.Language = speaking(i18n.English)
	_, _, err := bench.provisionChild(t, "lead-session")
	if err == nil || !strings.Contains(err.Error(), `"lead"`) || !strings.Contains(err.Error(), "worker") {
		t.Fatalf("error = %v, want the key and the accepted roles", err)
	}
}

func TestProvisionWorkerNamesTheDroppedServerToTheModelInEachLanguage(t *testing.T) {
	cases := []struct {
		name string
		lang i18n.Language
		want string
	}{
		{name: "english", lang: i18n.English, want: "the profile of the agent for role worker leaves out beta"},
		{name: "french", lang: i18n.French, want: "le profil de l'agent pour le rôle worker écarte beta"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bench := newBench(t, `{"worker": ["alpha"]}`)
			bench.needs.Language = speaking(tc.lang)
			dir, _, err := bench.provisionChild(t, "lead-session")
			if err != nil {
				t.Fatal(err)
			}
			for _, file := range []string{backendfixture.WorkspaceFile} {
				assertNamesDroppedServer(t, filepath.Join(dir, file), tc.want)
			}
		})
	}
}

func assertNamesDroppedServer(t *testing.T, path, want string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.ToLower(string(raw)), want) || !strings.Contains(string(raw), "mcp-profiles.json") {
		t.Fatalf("%s must name the dropped server and its restore route, got:\n%s", path, raw)
	}
}

func TestProvisionWithoutDroppedServerWritesNoMCPNotice(t *testing.T) {
	bench := newBench(t, `{"worker": ["alpha"]}`)
	dir, _, err := bench.provisionChild(t, "")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, backendfixture.WorkspaceFile))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "mcp-profiles.json") {
		t.Fatalf("a session that keeps every server must carry no MCP notice, got:\n%s", raw)
	}
}
