package bridge

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/skills"
)

func writeLongSkills(t *testing.T, workspace string, count int) {
	t.Helper()
	description := strings.Repeat("rollout notes ", 40)
	for i := range count {
		dir := filepath.Join(workspace, ".testbackend", "skills", fmt.Sprintf("skill-%d", i))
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
	isolateBridgeConfig(t, `{}`)
	workspace := t.TempDir()
	writeLongSkills(t, workspace, 3)
	floor := menuFloorFor(skills.NewEngine(skills.Roots(workspace, nil)), newBridgeMessages(testLogger()))
	session := newSkillSession(testLogger(), plainBackend{}, workspace, sequenceBudget(skills.Budget{Menu: floor + 1}))

	before, err := session.messages.catalog()
	if err != nil {
		t.Fatal(err)
	}
	in := make(chan contracts.Event, 2)
	in <- contracts.Event{T: eventwire.EventInput, Text: "first turn"}
	in <- contracts.Event{T: eventwire.EventInput, Text: "second turn"}
	close(in)
	sink := &recordSink{}
	runHubTurnsCtl(context.Background(), in, sink, plainBackend{}, nil, &turnController{}, sessionAffordances(session), nil)

	if refusals := refusedReplies(sink.events); len(refusals) != 0 {
		t.Fatalf("a budget covering the floor must not refuse any turn, got %q", refusals)
	}
	after, err := session.messages.catalog()
	if err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Fatal("the session must reuse the catalog it loaded, not load it again across turns")
	}
}
