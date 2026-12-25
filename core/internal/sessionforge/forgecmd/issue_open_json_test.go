package forgecmd_test

import (
	"encoding/json"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"

	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"
)

func TestOpenedIssueJSONSaysItIsLinkedToTheSession(t *testing.T) {
	st := sessionforgetest.State(t, sessionforgetest.Clone(t), "")
	reg := prRegistry(t, st, &writingIssueForge{})

	out, err := runIssue(t, reg, "open", "--name", "alpha", "--title", "Crash", "--json")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	fields := decodeOpenedIssue(t, out)
	if fields["linked"] != true {
		t.Fatalf("linked = %v in %q, want true", fields["linked"], out)
	}
	if fields["number"] != float64(9) || fields["title"] != "Crash" || fields["state"] != "open" || fields["url"] == "" {
		t.Fatalf("fields = %v, want the issue #9 kept with its existing fields", fields)
	}
}

func TestOpenedIssueJSONSaysItIsNotLinkedWhenTheSessionCannotTakeIt(t *testing.T) {
	st := sessionforgetest.State(t, sessionforgetest.Clone(t), "")
	if _, err := st.ClaimIssue(forgefake.Repo(t).String(), 9, "beta"); err != nil {
		t.Fatal(err)
	}
	reg := prRegistry(t, st, &writingIssueForge{})

	out, err := runIssue(t, reg, "open", "--name", "alpha", "--title", "Crash", "--json")
	if err != nil {
		t.Fatalf("open of a created issue failed: %v", err)
	}
	fields := decodeOpenedIssue(t, out)
	if fields["linked"] != false {
		t.Fatalf("linked = %v in %q, want false", fields["linked"], out)
	}
	if fields["number"] != float64(9) || fields["title"] != "Crash" {
		t.Fatalf("fields = %v, want the created issue #9 still described", fields)
	}
}

func decodeOpenedIssue(t *testing.T, out string) map[string]any {
	t.Helper()
	var fields map[string]any
	if err := json.Unmarshal([]byte(out), &fields); err != nil {
		t.Fatalf("open output %q is not JSON: %v", out, err)
	}
	return fields
}
