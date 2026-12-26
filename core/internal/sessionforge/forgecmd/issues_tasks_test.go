package forgecmd_test

import (
	"encoding/json"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

type issueTasksJSON struct {
	Issues []struct {
		Number int `json:"number"`
		Tasks  *struct {
			Done  int `json:"done"`
			Total int `json:"total"`
		} `json:"tasks"`
		Branch string `json:"branch"`
	} `json:"issues"`
}

func TestForgeIssuesAnswersTheTaskBoxesAndTheProposedBranch(t *testing.T) {
	withBoxes := issueNumbered(t, 3, "one")
	withBoxes.Body = "steps\n- [x] reproduce\n- [ ] fix\n"
	fake := &fakeIssueForge{pages: [][]contracts.Issue{{withBoxes, issueNumbered(t, 4, "two")}}}
	reg := forgeRegistry(t, fake)

	out, err := runForge(t, reg, "issues", "--project=work", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var listing issueTasksJSON
	if err := json.Unmarshal([]byte(out), &listing); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if len(listing.Issues) != 2 {
		t.Fatalf("listing = %+v, want two issues", listing)
	}
	first := listing.Issues[0]
	if first.Tasks == nil || first.Tasks.Done != 1 || first.Tasks.Total != 2 || first.Branch != "fix/3-one" {
		t.Fatalf("issue 3 = %+v, want tasks 1 of 2 and branch fix/3-one", first)
	}
	if strings.Contains(out, `"body"`) {
		t.Fatalf("listing carries the body: %s", out)
	}
}

func TestForgeIssuesOmitsTasksWithoutTaskBoxes(t *testing.T) {
	fake := &fakeIssueForge{pages: [][]contracts.Issue{{issueNumbered(t, 5, "plain")}}}
	reg := forgeRegistry(t, fake)

	out, err := runForge(t, reg, "issues", "--project=work", "--json")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, `"tasks"`) {
		t.Fatalf("issue without boxes answered tasks: %s", out)
	}
	if !strings.Contains(out, `"branch":"fix/5-plain"`) {
		t.Fatalf("issue without boxes lacks its branch: %s", out)
	}
}
