package mcpcmd_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher/core/declaration"
)

func loadingOfListed(t *testing.T, desk *desk, name string) string {
	t.Helper()
	out, err := desk.runJSON(t, "list", nil)
	if err != nil {
		t.Fatal(err)
	}
	var entries []struct {
		Name    string `json:"name"`
		Loading string `json:"loading"`
	}
	if err := json.Unmarshal([]byte(out), &entries); err != nil {
		t.Fatalf("list is not JSON: %v\n%s", err, out)
	}
	for _, entry := range entries {
		if entry.Name == name {
			return entry.Loading
		}
	}
	t.Fatalf("list holds no %q: %s", name, out)
	return ""
}

func engineWithFiles(files backend.MCPFilesDeclaration) declaration.MCPEngine {
	return declaration.MCPEngine{Kind: "fake", DisplayName: "Fake", Files: files}
}

func TestMCPLoadingSetsTheLoadingTheListingShows(t *testing.T) {
	desk := newDesk(t, setup{})
	desk.addDocs(t)
	if got := loadingOfListed(t, desk, "docs"); got != "on_demand" {
		t.Fatalf("fresh server loading = %q, want on_demand", got)
	}
	if _, err := desk.run(t, "loading", args{"name": "docs", "mode": "always"}); err != nil {
		t.Fatal(err)
	}
	if got := loadingOfListed(t, desk, "docs"); got != "always" {
		t.Fatalf("loading after always = %q, want always", got)
	}
	if _, err := desk.run(t, "loading", args{"name": "docs", "mode": "on_demand"}); err != nil {
		t.Fatal(err)
	}
	if got := loadingOfListed(t, desk, "docs"); got != "on_demand" {
		t.Fatalf("loading after on_demand = %q, want on_demand", got)
	}
}

func TestMCPListShowsTheAlwaysLoadLineOnlyForAlwaysLoadedServers(t *testing.T) {
	desk := newDesk(t, setup{})
	desk.addDocs(t)
	before, err := desk.run(t, "list", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := desk.run(t, "loading", args{"name": "docs", "mode": "always"}); err != nil {
		t.Fatal(err)
	}
	after, err := desk.run(t, "list", nil)
	if err != nil {
		t.Fatal(err)
	}
	if after == before {
		t.Fatalf("list text does not change when the server loads always:\n%s", after)
	}
}

func TestMCPLoadingRefusalsLeaveTheStateAsItWas(t *testing.T) {
	cases := map[string]args{
		"no name":    {"mode": "always"},
		"unknown":    {"name": "ghost", "mode": "always"},
		"bad mode":   {"name": "docs", "mode": "sometimes"},
		"no mode":    {"name": "docs"},
		"self tools": {"name": "herrscher", "mode": "always"},
	}
	for label, given := range cases {
		t.Run(label, func(t *testing.T) {
			desk := newDesk(t, setup{})
			desk.addDocs(t)
			if _, err := desk.run(t, "loading", given); err == nil {
				t.Fatalf("loading %v was accepted", given)
			}
			if got := desk.store.MCPAlwaysLoaded(); len(got) != 0 {
				t.Fatalf("always loaded after the refusal = %v, want none", got)
			}
		})
	}
}

func TestMCPLoadingWarnsWhenAnEngineReadsItsServersFromAFileThatIgnoresIt(t *testing.T) {
	desk := newDesk(t, setup{engines: []declaration.MCPEngine{engineWithFiles(backend.MCPFilesDeclaration{User: ".fake.json", Worktree: ".fake/mcp.json", Section: "mcpServers"})}})
	desk.addDocs(t)
	out, err := desk.run(t, "loading", args{"name": "docs", "mode": "always"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Fake") {
		t.Fatalf("reply = %q, want the warning naming the engine that ignores the loading", out)
	}
}

func TestMCPLoadingDoesNotWarnWhenTheEngineHonorsIt(t *testing.T) {
	desk := newDesk(t, setup{engines: []declaration.MCPEngine{engineWithFiles(backend.MCPFilesDeclaration{User: ".fake.json", Worktree: ".fake/mcp.json", Section: "mcpServers", AlwaysLoads: true})}})
	desk.addDocs(t)
	out, err := desk.run(t, "loading", args{"name": "docs", "mode": "always"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "Fake") {
		t.Fatalf("reply = %q, want no warning for an engine that honors the loading", out)
	}
}

func TestMCPLoadingDoesNotWarnForOnDemand(t *testing.T) {
	desk := newDesk(t, setup{engines: []declaration.MCPEngine{engineWithFiles(backend.MCPFilesDeclaration{User: ".fake.json", Worktree: ".fake/mcp.json", Section: "mcpServers"})}})
	desk.addDocs(t)
	out, err := desk.run(t, "loading", args{"name": "docs", "mode": "on_demand"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "Fake") {
		t.Fatalf("reply = %q, want no warning when the server is not always loaded", out)
	}
}
