package mcpcmd_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/declaration"
)

type discoveredRow struct {
	File    string   `json:"file"`
	Label   string   `json:"label"`
	Servers []string `json:"servers"`
}

func engineReading(user string) declaration.MCPEngine {
	return declaration.MCPEngine{Kind: "fake", DisplayName: "Fake", Files: backend.MCPFilesDeclaration{User: user, Section: "mcpServers"}}
}

func placedAt(t *testing.T, home, rel, content string) string {
	t.Helper()
	path := filepath.Join(home, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func discoveredJSON(t *testing.T, d *desk) []discoveredRow {
	t.Helper()
	out, err := d.runJSON(t, "discover", args{})
	if err != nil {
		t.Fatal(err)
	}
	var rows []discoveredRow
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("discover --json is not a list of rows: %v\n%s", err, out)
	}
	return rows
}

func TestMCPDiscoverListsTheServersOfTheDeclaredFileSortedByName(t *testing.T) {
	desk := newDesk(t, setup{engines: []declaration.MCPEngine{engineReading(".fake/servers.json")}})
	path := placedAt(t, desk.home, ".fake/servers.json", `{"mcpServers":{"zeta":{"command":"z"},"alpha":{"command":"a"}}}`)
	rows := discoveredJSON(t, desk)
	if len(rows) != 1 {
		t.Fatalf("rows = %+v, want the one declared file", rows)
	}
	if rows[0].File != path || rows[0].Label != "~/.fake/servers.json" {
		t.Fatalf("row = %+v, want the file %s under the label ~/.fake/servers.json", rows[0], path)
	}
	if !slices.Equal(rows[0].Servers, []string{"alpha", "zeta"}) {
		t.Fatalf("servers = %v, want them sorted by name", rows[0].Servers)
	}
}

func TestMCPDiscoverListsTheFilesSortedByPath(t *testing.T) {
	desk := newDesk(t, setup{engines: []declaration.MCPEngine{engineReading(".fake/zeta.json"), engineReading(".fake/alpha.json")}})
	placedAt(t, desk.home, ".fake/zeta.json", `{"mcpServers":{"z":{"command":"z"}}}`)
	placedAt(t, desk.home, ".fake/alpha.json", `{"mcpServers":{"a":{"command":"a"}}}`)
	rows := discoveredJSON(t, desk)
	if len(rows) != 2 || rows[0].Label != "~/.fake/alpha.json" || rows[1].Label != "~/.fake/zeta.json" {
		t.Fatalf("rows = %+v, want the files sorted by path", rows)
	}
}

func TestMCPDiscoverReadsTheFormatAnEngineDeclares(t *testing.T) {
	const content = "header\n" + `{"mcpServers":{"docs":{"command":"docs-mcp"}}}`
	desk := newDesk(t, setup{engines: []declaration.MCPEngine{engineReading(".fake/servers" + backendfixture.MCPConfigExtension)}})
	placedAt(t, desk.home, ".fake/servers"+backendfixture.MCPConfigExtension, content)
	rows := discoveredJSON(t, desk)
	if len(rows) != 1 || !slices.Equal(rows[0].Servers, []string{"docs"}) {
		t.Fatalf("rows = %+v, want docs read from the declared format", rows)
	}
}

func TestMCPDiscoverLeavesOutAnAbsentFileAndAFileWithNoServer(t *testing.T) {
	desk := newDesk(t, setup{engines: []declaration.MCPEngine{engineReading(".fake/absent.json"), engineReading(".fake/empty.json")}})
	placedAt(t, desk.home, ".fake/empty.json", `{"mcpServers":{}}`)
	if rows := discoveredJSON(t, desk); len(rows) != 0 {
		t.Fatalf("rows = %+v, want none for an absent file and a file with no server", rows)
	}
	out, err := desk.run(t, "discover", args{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "no MCP server declared") {
		t.Fatalf("text = %q, want the none line", out)
	}
}

func TestMCPDiscoverNamesAFileItCannotReadAndKeepsTheOthers(t *testing.T) {
	cases := map[string]struct {
		rel     string
		prepare func(t *testing.T, home string)
		phrase  string
	}{
		"malformed": {
			rel: ".fake/bad.json",
			prepare: func(t *testing.T, home string) {
				t.Helper()
				placedAt(t, home, ".fake/bad.json", `{"mcpServers":`)
			},
			phrase: "no valid server",
		},
		"too large": {
			rel: ".fake/big.json",
			prepare: func(t *testing.T, home string) {
				t.Helper()
				placedAt(t, home, ".fake/big.json", `{"mcpServers":{}}`+strings.Repeat(" ", 1<<20))
			},
			phrase: "too large",
		},
		"symbolic link": {
			rel: ".fake/link.json",
			prepare: func(t *testing.T, home string) {
				t.Helper()
				target := placedAt(t, home, ".fake/target.json", `{"mcpServers":{"linked":{"command":"l"}}}`)
				if err := os.Symlink(target, filepath.Join(home, ".fake", "link.json")); err != nil {
					t.Fatal(err)
				}
			},
			phrase: "symbolic link",
		},
		"reserved name": {
			rel: ".fake/reserved.json",
			prepare: func(t *testing.T, home string) {
				t.Helper()
				placedAt(t, home, ".fake/reserved.json", `{"mcpServers":{"herrscher":{"command":"h"},"ok":{"command":"o"}}}`)
			},
			phrase: "the import would refuse",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			desk := newDesk(t, setup{engines: []declaration.MCPEngine{engineReading(tc.rel), engineReading(".fake/good.json")}})
			tc.prepare(t, desk.home)
			placedAt(t, desk.home, ".fake/good.json", `{"mcpServers":{"good":{"command":"g"}}}`)
			rows := discoveredJSON(t, desk)
			if len(rows) != 1 || rows[0].Label != "~/.fake/good.json" || !slices.Equal(rows[0].Servers, []string{"good"}) {
				t.Fatalf("rows = %+v, want only the readable file", rows)
			}
			out, err := desk.run(t, "discover", args{})
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out, "~/"+tc.rel) || !strings.Contains(out, tc.phrase) {
				t.Fatalf("text = %q, want the file %s and why it is left out (%q)", out, tc.rel, tc.phrase)
			}
		})
	}
}

func TestMCPDiscoverListsAPathOnceWhenTwoEnginesShareIt(t *testing.T) {
	desk := newDesk(t, setup{engines: []declaration.MCPEngine{engineReading(".fake/shared.json"), engineReading(".fake/./shared.json")}})
	placedAt(t, desk.home, ".fake/shared.json", `{"mcpServers":{"shared":{"command":"s"}}}`)
	if rows := discoveredJSON(t, desk); len(rows) != 1 {
		t.Fatalf("rows = %+v, want the shared path once", rows)
	}
}

func TestMCPDiscoverNeverPrintsASecretOfTheFile(t *testing.T) {
	const secret = "discover-secret-value-417"
	desk := newDesk(t, setup{engines: []declaration.MCPEngine{engineReading(".fake/secret.json")}})
	placedAt(t, desk.home, ".fake/secret.json", `{"mcpServers":{"docs":{"command":"docs","args":["--token","`+secret+`"],"env":{"TOKEN":"`+secret+`"},"url":"https://example.test/?key=`+secret+`"}}}`)
	out, err := desk.runJSON(t, "discover", args{})
	if err != nil {
		t.Fatal(err)
	}
	text, err := desk.run(t, "discover", args{})
	if err != nil {
		t.Fatal(err)
	}
	for _, shown := range []string{out, text} {
		if strings.Contains(shown, secret) {
			t.Fatalf("discover prints the secret of the file: %s", shown)
		}
	}
}

func TestMCPDiscoverDoesNotListANameTheImportRefuses(t *testing.T) {
	desk := newDesk(t, setup{engines: []declaration.MCPEngine{engineReading(".fake/name.json")}})
	placedAt(t, desk.home, ".fake/name.json", `{"mcpServers":{"ok":{"command":"o"},"bad name!":{"command":"b"}}}`)
	if rows := discoveredJSON(t, desk); len(rows) != 0 {
		t.Fatalf("rows = %+v, want the file left out whole when one name is refused", rows)
	}
	if _, err := desk.run(t, "import", args{"from": filepath.Join(desk.home, ".fake", "name.json")}); err == nil {
		t.Fatal("the import accepted the name discover left out")
	}
}

func TestMCPDiscoverLeavesTheRegistryAndTheDiskAsTheyWere(t *testing.T) {
	desk := newDesk(t, setup{engines: []declaration.MCPEngine{engineReading(".fake/known.json")}})
	placedAt(t, desk.home, ".fake/known.json", `{"mcpServers":{"known":{"command":"k"}}}`)
	before := listedText(t, desk)
	treeBefore := treeOf(t, desk.home)
	if rows := discoveredJSON(t, desk); len(rows) != 1 {
		t.Fatalf("rows = %+v, want the declared file", rows)
	}
	if _, ok := desk.store.FindMCPServer("known"); ok {
		t.Fatal("discover registered a server of the file")
	}
	if after := listedText(t, desk); after != before {
		t.Fatalf("mcp list changed after discover: %q became %q", before, after)
	}
	if treeAfter := treeOf(t, desk.home); !slices.Equal(treeAfter, treeBefore) {
		t.Fatalf("discover changed the home directory: %v became %v", treeBefore, treeAfter)
	}
}

func listedText(t *testing.T, d *desk) string {
	t.Helper()
	out, err := d.run(t, "list", args{})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func treeOf(t *testing.T, home string) []string {
	t.Helper()
	var tree []string
	err := filepath.WalkDir(home, func(path string, _ os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		tree = append(tree, path)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

func TestMCPDiscoverListsNothingWhenNoEngineDeclaresFiles(t *testing.T) {
	desk := newDesk(t, setup{})
	if out, err := desk.runJSON(t, "discover", args{}); err != nil || strings.TrimSpace(out) != "[]" {
		t.Fatalf("out = %q err = %v, want an empty list when no engine declares files", out, err)
	}
}
