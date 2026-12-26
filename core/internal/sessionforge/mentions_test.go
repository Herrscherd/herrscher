package sessionforge

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

type mentionForge struct {
	contracts.Forge
	issue   contracts.Issue
	pull    contracts.PullRequest
	checks  []contracts.Check
	failure error
}

func (f mentionForge) Issue(context.Context, contracts.IssueRef) (contracts.Issue, error) {
	return f.issue, f.failure
}

func (f mentionForge) PullRequest(context.Context, contracts.PullRequestRef, contracts.Revision) (contracts.PullRequest, error) {
	return f.pull, f.failure
}

func (f mentionForge) Checks(context.Context, contracts.ForgeRepoRef, contracts.CommitSHA, contracts.PageRequest) (contracts.Page[contracts.Check], error) {
	return contracts.Page[contracts.Check]{Items: f.checks}, nil
}

func mentionRepo(t *testing.T) contracts.ForgeRepoRef {
	t.Helper()
	repo, err := contracts.ParseRepoRef("github.com/herrscherd/herrscher")
	if err != nil {
		t.Fatal(err)
	}
	return repo
}

func TestMentionNumbersReadsOnlyBareNumbers(t *testing.T) {
	cases := []struct {
		name string
		text string
		want []int
	}{
		{name: "bare number", text: "voir #28", want: []int{28}},
		{name: "prefixed number is not read", text: "dépôt#28", want: nil},
		{name: "number glued to a word is not read", text: "x#3y", want: nil},
		{name: "zero is not a number", text: "#0", want: nil},
		{name: "doubled hash is not read", text: "##4", want: nil},
		{name: "each number once, in order", text: "#1, #2 et #1", want: []int{1, 2}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := MentionNumbers(tc.text); !slices.Equal(got, tc.want) {
				t.Fatalf("MentionNumbers(%q) = %v, want %v", tc.text, got, tc.want)
			}
		})
	}
}

func TestMentionNumbersStopsAtTheLimit(t *testing.T) {
	text := "#1 #2 #3 #4 #5 #6 #7 #8"
	if got := MentionNumbers(text); len(got) != mentionLimit {
		t.Fatalf("got %d numbers, want %d: %v", len(got), mentionLimit, got)
	}
}

func TestMentionOfReadsAnOpenPullRequestWithItsChecks(t *testing.T) {
	repo := mentionRepo(t)
	fake := mentionForge{
		issue:  contracts.Issue{IsPullRequest: true},
		pull:   contracts.PullRequest{Title: "Ajoute le lien", State: contracts.PullRequestOpen},
		checks: []contracts.Check{{Name: "ci", Status: contracts.CheckCompleted, Conclusion: contracts.ConclusionFailure}, {Name: "lint", Status: contracts.CheckCompleted, Conclusion: contracts.ConclusionSuccess}},
	}
	fact, ok := origin{forge: fake, repo: repo}.mentionOf(context.Background(), 5)
	if !ok {
		t.Fatal("an open pull request was not read")
	}
	if fact.Kind != contracts.MentionPullRequest || fact.State != contracts.MentionOpen || fact.Title != "Ajoute le lien" {
		t.Fatalf("pull request fact = %+v", fact)
	}
	if len(fact.Checks) != 2 || fact.Checks[0].State != contracts.MentionCheckFailed || fact.Checks[1].State != contracts.MentionCheckPassed {
		t.Fatalf("checks = %+v, want ci failed then lint passed", fact.Checks)
	}
}

func TestMentionOfReadsNoChecksOfAClosedPullRequest(t *testing.T) {
	fake := mentionForge{
		issue:  contracts.Issue{IsPullRequest: true},
		pull:   contracts.PullRequest{Title: "Ancien", State: contracts.PullRequestMerged},
		checks: []contracts.Check{{Name: "ci", Status: contracts.CheckCompleted, Conclusion: contracts.ConclusionFailure}},
	}
	fact, ok := origin{forge: fake, repo: mentionRepo(t)}.mentionOf(context.Background(), 6)
	if !ok || fact.State != contracts.MentionMerged || fact.Checks != nil {
		t.Fatalf("merged pull request fact = %+v, ok %t, want merged without checks", fact, ok)
	}
}

func TestMentionOfReadsAClosedIssueWithItsBody(t *testing.T) {
	fake := mentionForge{issue: contracts.Issue{Title: "Bug", Body: "corps", State: contracts.IssueClosed}}
	fact, ok := origin{forge: fake, repo: mentionRepo(t)}.mentionOf(context.Background(), 9)
	if !ok || fact.Kind != contracts.MentionIssue || fact.State != contracts.MentionClosed || fact.Body != "corps" {
		t.Fatalf("issue fact = %+v, ok %t", fact, ok)
	}
}

func TestMentionOfClipsTheBodyToItsBound(t *testing.T) {
	fake := mentionForge{issue: contracts.Issue{Body: strings.Repeat("a", mentionBodyBytes+10), State: contracts.IssueOpen}}
	fact, ok := origin{forge: fake, repo: mentionRepo(t)}.mentionOf(context.Background(), 9)
	if !ok || len(fact.Body) != mentionBodyBytes {
		t.Fatalf("body of %d bytes, want %d", len(fact.Body), mentionBodyBytes)
	}
}

func TestMentionOfDropsAnItemTheForgeCannotRead(t *testing.T) {
	fake := mentionForge{failure: errors.New("unreachable")}
	if _, ok := (origin{forge: fake, repo: mentionRepo(t)}).mentionOf(context.Background(), 9); ok {
		t.Fatal("an unreadable item was reported as a mention")
	}
}
