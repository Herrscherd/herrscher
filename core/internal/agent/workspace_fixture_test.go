package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

const (
	testHerrscherBin = "/opt/herrscher/bin/herrscher"
	fixtureFile      = backendfixture.WorkspaceFile
)

func fixtureAgent(a Agent) Agent {
	ensureFixtureDeclared()
	a.Backend = backendfixture.Kind
	return a
}

func TestMain(m *testing.M) {
	ensureFixtureDeclared()
	os.Exit(gitenvtest.RunMain(m))
}

func ensureFixtureDeclared() {
	if _, declared := declaration.Of(backendfixture.Kind); !declared {
		backendfixture.Declare(&contracts.Default)
	}
}

func readFixtureWorkspace(t *testing.T, worktree string) backendfixture.Workspace {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(worktree, fixtureFile))
	if err != nil {
		t.Fatal(err)
	}
	var document backendfixture.Workspace
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatalf("%s is not a workspace document: %v\n%s", fixtureFile, err, raw)
	}
	return document
}

func writeHomeFiles(t *testing.T, home string) {
	t.Helper()
	for name, content := range map[string]string{soulFile: "# Soul", settingsFile: "{}"} {
		if err := os.WriteFile(filepath.Join(home, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func readFileBytes(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
