package bridge

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/skills"
)

func writeLongSkills(t *testing.T, workspace string, count int) {
	t.Helper()
	description := strings.Repeat("rollout notes ", 40)
	for i := range count {
		dir := filepath.Join(workspace, ".claude", "skills", fmt.Sprintf("skill-%d", i))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		content := fmt.Sprintf("---\nname: skill-%d\ndescription: %s\n---\nBODY\n", i, description)
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSkillCatalogIsLoadedOncePerSessionAcrossTurns(t *testing.T) {
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	workspace := t.TempDir()
	writeLongSkills(t, workspace, 3)
	floorEngine := skills.NewEngine(skills.Roots(workspace, nil))
	messages := newBridgeMessages()
	floor := max(
		floorEngine.MenuFloor(newSkillNotices(i18n.English, messages)),
		floorEngine.MenuFloor(newSkillNotices(i18n.French, messages)),
	)
	budget := skills.Budget{Menu: floor + 1}

	loads := 0
	counted := &bridgeMessages{catalog: sync.OnceValues(func() (*i18n.Catalog, error) {
		loads++
		return loadBridgeCatalog()
	})}

	input := make(chan contracts.Event, 2)
	input <- contracts.Event{T: eventwire.EventInput, Text: "first turn"}
	input <- contracts.Event{T: eventwire.EventInput, Text: "second turn"}
	close(input)
	out := make(chan contracts.Event, 64)

	setup := skillSetup{dir: workspace, budget: budget, messages: counted}
	if err := serveTurns(context.Background(), setup, plainBackend{}, nil, input, out); err != nil {
		t.Fatalf("serveTurns: %v", err)
	}
	if loads != 1 {
		t.Fatalf("catalog loaded %d times over two turns, want once per session", loads)
	}
}
