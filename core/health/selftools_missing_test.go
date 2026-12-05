package health_test

import (
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/health"
)

func TestTheSelfToolsLineNamesAnEntryMissingFromAHandEditedFile(t *testing.T) {
	out := tableOf(t, selfToolsSnapshot(health.SelfTools{Enabled: true, Missing: []string{"s1: .mcp.json"}}))
	if !strings.Contains(out, "herrscher entry missing, edited by hand: s1: .mcp.json") {
		t.Fatalf("the self tools line does not name the missing entry: %s", out)
	}
}
