package sessionforge_test

import (
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/worktreerules"
)

func TestIssueBranchNamesAFixForABugAndAFeatureOtherwise(t *testing.T) {
	for _, tc := range []struct {
		title, want string
		labels      []string
	}{
		{"État legacy", "feat/277-etat-legacy", nil},
		{"État legacy", "fix/277-etat-legacy", []string{"Bug"}},
		{"Refactor: the (big) one!!", "feat/277-refactor-the-big-one", []string{"enhancement"}},
		{"   ", "feat/277", nil},
		{strings.Repeat("mot ", 30), "feat/277-mot-mot-mot-mot-mot-mot-mot-mot-mot-mot-mot-mot", nil},
	} {
		ref, err := contracts.NewIssueRef(forgefake.Repo(t), 277)
		if err != nil {
			t.Fatal(err)
		}
		issue := contracts.Issue{Ref: ref, Title: tc.title, Labels: tc.labels}
		if got := sessionforge.IssueBranch(issue, worktreerules.Template{}); got != tc.want {
			t.Fatalf("IssueBranch(%q, %v) = %q, want %q", tc.title, tc.labels, got, tc.want)
		}
	}
}
