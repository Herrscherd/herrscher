package forgecmd_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	contractsforge "github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
)

type fakeIssueForge struct {
	contractsforge.Forge

	queries      []contractsforge.IssueQuery
	pages        [][]contractsforge.Issue
	closed       [][]contractsforge.Issue
	issue        contractsforge.Issue
	pullRequests []int
	asked        []contractsforge.IssueRef
	limited      error
}

func (f *fakeIssueForge) Issues(_ context.Context, _ contractsforge.RepoRef, query contractsforge.IssueQuery, page contractsforge.PageRequest) (contractsforge.Page[contractsforge.Issue], error) {
	f.queries = append(f.queries, query)
	if query.Listed() == contractsforge.IssueClosed {
		return forgefake.PageAt(f.closedPages(), page.Cursor), nil
	}
	return forgefake.PageAt(f.pages, page.Cursor), nil
}

func (f *fakeIssueForge) closedPages() [][]contractsforge.Issue {
	if f.closed == nil {
		return [][]contractsforge.Issue{{}}
	}
	return f.closed
}

func (f *fakeIssueForge) Issue(_ context.Context, ref contractsforge.IssueRef) (contractsforge.Issue, error) {
	f.asked = append(f.asked, ref)
	if f.limited != nil {
		return contractsforge.Issue{}, f.limited
	}
	if slices.Contains(f.pullRequests, ref.Number()) {
		return contractsforge.Issue{}, fmt.Errorf("issue %d of %s: the number names a pull request: %w", ref.Number(), ref.Repo(), contractsforge.ErrNotFound)
	}
	if f.issue.Ref.Number() != ref.Number() {
		return contractsforge.Issue{}, contractsforge.ErrNotFound
	}
	return f.issue, nil
}

func issueNumbered(t *testing.T, number int, title string) contractsforge.Issue {
	t.Helper()
	ref, err := contractsforge.NewIssueRef(forgefake.Repo(t), number)
	if err != nil {
		t.Fatal(err)
	}
	return contractsforge.Issue{Ref: ref, Title: title, Body: "steps", URL: "https://forge.example.test/acme/widget/issues/" + title, State: contractsforge.IssueOpen, Labels: []string{"bug"}}
}

func pullRequestNumbered(t *testing.T, number int) contractsforge.Issue {
	t.Helper()
	issue := issueNumbered(t, number, "Pull request")
	issue.URL = fmt.Sprintf("https://forge.example.test/acme/widget/pull/%d", number)
	issue.IsPullRequest = true
	return issue
}

func TestIssueListReadsEveryPageOfTheSessionsRepository(t *testing.T) {
	st := sessionforgetest.State(t, sessionforgetest.Clone(t), "")
	fake := &fakeIssueForge{closed: [][]contractsforge.Issue{{issueNumbered(t, 3, "one")}, {issueNumbered(t, 4, "two")}}}
	reg := prRegistry(t, st, fake)

	out, err := runIssue(t, reg, "list", "--name", "alpha", "--state", "closed", "--labels", "bug, ui", "--json")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	var listing issuesJSON
	if err := json.Unmarshal([]byte(out), &listing); err != nil {
		t.Fatalf("list output %q: %v", out, err)
	}
	views := listing.Issues
	if listing.Truncated || len(views) != 2 || views[0].Number != 3 || views[1].Number != 4 || views[0].Body != "" {
		t.Fatalf("views = %+v, want #3 then #4 without their bodies", views)
	}
	if query := fake.queries[0]; query.State != contractsforge.IssueClosed || !slices.Equal(query.Labels, []string{"bug", "ui"}) {
		t.Fatalf("query = %+v, want closed issues labelled bug and ui", query)
	}
}

func TestIssueListLeavesPullRequestsOut(t *testing.T) {
	st := sessionforgetest.State(t, sessionforgetest.Clone(t), "")
	fake := &fakeIssueForge{pages: [][]contractsforge.Issue{
		{issueNumbered(t, 1, "a"), pullRequestNumbered(t, 2), issueNumbered(t, 3, "b")},
		{pullRequestNumbered(t, 4), issueNumbered(t, 5, "c")},
	}}
	reg := prRegistry(t, st, fake)

	out, err := runIssue(t, reg, "list", "--name", "alpha", "--json")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	var listing issuesJSON
	if err := json.Unmarshal([]byte(out), &listing); err != nil {
		t.Fatalf("list output %q: %v", out, err)
	}
	numbers := make([]int, 0, len(listing.Issues))
	for _, view := range listing.Issues {
		numbers = append(numbers, view.Number)
	}
	if !slices.Equal(numbers, []int{1, 3, 5}) || listing.Truncated {
		t.Fatalf("numbers = %v truncated %v, want the issues #1, #3, #5 and no pull request", numbers, listing.Truncated)
	}
}

func TestIssueLimitCountsOnlyIssuesAcrossPages(t *testing.T) {
	st := sessionforgetest.State(t, sessionforgetest.Clone(t), "")
	fake := &fakeIssueForge{pages: [][]contractsforge.Issue{
		{pullRequestNumbered(t, 1), pullRequestNumbered(t, 2), issueNumbered(t, 3, "a")},
		{pullRequestNumbered(t, 4), issueNumbered(t, 5, "b"), issueNumbered(t, 6, "c")},
	}}
	reg := prRegistry(t, st, fake)

	out, err := runIssue(t, reg, "list", "--name", "alpha", "--limit", "2")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if !strings.Contains(out, "#3") || !strings.Contains(out, "#5") || strings.Contains(out, "#6") || strings.Contains(out, "#1") || strings.Contains(out, "#4") {
		t.Fatalf("list output %q, want #3 and #5 only, the pull requests skipped and the limit reached on issues", out)
	}
	if !strings.Contains(out, "--limit") {
		t.Fatalf("list output %q, want the line naming --limit", out)
	}
}

func TestIssueShowNamesAPullRequestNumberAsNotFound(t *testing.T) {
	st := sessionforgetest.State(t, sessionforgetest.Clone(t), "")
	fake := &fakeIssueForge{issue: issueNumbered(t, 7, "seven"), pullRequests: []int{8}}
	reg := prRegistry(t, st, fake)

	_, err := runIssue(t, reg, "show", "--name", "alpha", "--number", "8")
	if !errors.Is(err, contractsforge.ErrNotFound) {
		t.Fatalf("show of a pull request number: %v, want the not-found refusal", err)
	}
	message := err.Error()
	if !strings.Contains(message, "#8") || !strings.Contains(message, "pull request") || strings.Contains(message, "names a pull request") {
		t.Fatalf("show message %q, want #8 named with the pull request hint and not the plugin text", message)
	}
}

func TestIssueListSaysSoWhenTheLimitCutsAListOfPullRequests(t *testing.T) {
	st := sessionforgetest.State(t, sessionforgetest.Clone(t), "")
	pages := make([][]contractsforge.Issue, 0, forge.MaxPages+1)
	for number := 1; number <= forge.MaxPages+1; number++ {
		pages = append(pages, []contractsforge.Issue{pullRequestNumbered(t, number)})
	}
	reg := prRegistry(t, st, &fakeIssueForge{pages: pages})

	out, err := runIssue(t, reg, "list", "--name", "alpha")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if !strings.Contains(out, "--limit") {
		t.Fatalf("list output %q, want the truncation line naming --limit, not the empty listing", out)
	}
}

func TestIssueListStopsAtItsLimitAndSaysSo(t *testing.T) {
	st := sessionforgetest.State(t, sessionforgetest.Clone(t), "")
	fake := &fakeIssueForge{pages: [][]contractsforge.Issue{{issueNumbered(t, 1, "a"), issueNumbered(t, 2, "b")}, {issueNumbered(t, 3, "c")}}}
	reg := prRegistry(t, st, fake)
	out, err := runIssue(t, reg, "list", "--name", "alpha", "--limit", "2")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if !strings.Contains(out, "#2") || strings.Contains(out, "#3") || !strings.Contains(out, "--limit") {
		t.Fatalf("list output %q, want the first two and a line naming --limit", out)
	}
	if _, err := runIssue(t, reg, "list", "--name", "alpha", "--limit", "0"); !errors.Is(err, sessionforge.ErrIssueLimit) {
		t.Fatalf("limit 0: %v, want the limit refusal", err)
	}
}

func TestIssueShowGivesTheBodyAndRefusesANumberThatIsNotOne(t *testing.T) {
	st := sessionforgetest.State(t, sessionforgetest.Clone(t), "")
	fake := &fakeIssueForge{issue: issueNumbered(t, 7, "seven")}
	reg := prRegistry(t, st, fake)

	out, err := runIssue(t, reg, "show", "--name", "alpha", "--number", "#7")
	if err != nil {
		t.Fatalf("show: %v", err)
	}
	if !strings.Contains(out, "#7 seven") || !strings.Contains(out, "steps") {
		t.Fatalf("show output %q, want the title and the body of #7", out)
	}
	if _, err := runIssue(t, reg, "show", "--name", "alpha", "--number", "seven"); !errors.Is(err, sessionforge.ErrIssueNumber) {
		t.Fatalf("show of a word: %v, want the number refusal", err)
	}
	if len(fake.asked) != 1 {
		t.Fatalf("the forge was asked %d times, want once: a bad number never reaches it", len(fake.asked))
	}
}

func TestIssueTextNeverSendsAControlSequenceOfTheForgeToTheTerminal(t *testing.T) {
	st := sessionforgetest.State(t, sessionforgetest.Clone(t), "")
	issue := issueNumbered(t, 7, "seven")
	issue.Body = "first\r\nsecond\x1b[2J"
	issue.URL = "https://forge.example.test/\x1b[31m"
	issue.Labels = []string{"bug\x1b[0m"}
	reg := prRegistry(t, st, &fakeIssueForge{issue: issue, pages: [][]contractsforge.Issue{{issue}}})

	shown, err := runIssue(t, reg, "show", "--name", "alpha", "--number", "7")
	if err != nil {
		t.Fatalf("show: %v", err)
	}
	listed, err := runIssue(t, reg, "list", "--name", "alpha")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if strings.ContainsAny(shown+listed, "\x1b\r") {
		t.Fatalf("a raw control reaches the terminal: show %q, list %q", shown, listed)
	}
	if !strings.Contains(shown, "first\nsecond") {
		t.Fatalf("show output %q, want the lines of the body kept", shown)
	}
}

type writingIssueForge struct {
	fakeIssueForge

	drafts   []contractsforge.IssueDraft
	comments map[int]string
}

func (f *writingIssueForge) OpenIssue(_ context.Context, draft contractsforge.IssueDraft) (contractsforge.Issue, error) {
	f.drafts = append(f.drafts, draft)
	ref, err := contractsforge.NewIssueRef(draft.Repo, 9)
	if err != nil {
		return contractsforge.Issue{}, err
	}
	return contractsforge.Issue{Ref: ref, Title: draft.Title, URL: "https://forge.example.test/acme/widget/issues/9", State: contractsforge.IssueOpen}, nil
}

func (f *writingIssueForge) CommentOnIssue(_ context.Context, ref contractsforge.IssueRef, body string) error {
	if f.comments == nil {
		f.comments = make(map[int]string)
	}
	f.comments[ref.Number()] = body
	return nil
}

func TestIssueOpenAndCommentGoThroughTheForgeOfTheSessionsRepository(t *testing.T) {
	st := sessionforgetest.State(t, sessionforgetest.Clone(t), "")
	fake := &writingIssueForge{}
	reg := prRegistry(t, st, fake)

	out, err := runIssue(t, reg, "open", "--name", "alpha", "--title", "Crash", "--body=--verbose breaks it", "--labels", "bug")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if !strings.Contains(out, "#9") || !strings.Contains(out, "issues/9") {
		t.Fatalf("open output %q, want #9 and its URL", out)
	}
	draft := fake.drafts[0]
	if draft.Title != "Crash" || draft.Body != "--verbose breaks it" || !slices.Equal(draft.Labels, []string{"bug"}) || draft.Repo.String() != forgefake.Repo(t).String() {
		t.Fatalf("draft = %+v, want the title, body and label on acme/widget", draft)
	}
	if _, err := runIssue(t, reg, "comment", "--name", "alpha", "--number", "9", "--body", "fixed"); err != nil {
		t.Fatalf("comment: %v", err)
	}
	if fake.comments[9] != "fixed" {
		t.Fatalf("comments = %v, want fixed on #9", fake.comments)
	}
}

func TestIssueOpenSaysSoWhenTheForgeCannotWrite(t *testing.T) {
	st := sessionforgetest.State(t, sessionforgetest.Clone(t), "")
	reg := prRegistry(t, st, &fakeIssueForge{})
	if _, err := runIssue(t, reg, "open", "--name", "alpha", "--title", "Crash"); !errors.Is(err, sessionforge.ErrNoIssueWriter) {
		t.Fatalf("open on a read-only forge: %v, want the no-writer refusal", err)
	}
}

type replyingPRForge struct {
	forgefake.Fake

	replies map[string]string
}

func (f *replyingPRForge) ReplyToThread(_ context.Context, thread contractsforge.ThreadRef, body string) error {
	if f.replies == nil {
		f.replies = make(map[string]string)
	}
	f.replies[thread.ID()] = body
	return nil
}

func TestPRReplyAnswersTheNamedThreadOfTheSessionsPullRequest(t *testing.T) {
	st := sessionforgetest.State(t, sessionforgetest.Clone(t), "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	fake := &replyingPRForge{Fake: forgefake.Fake{Pull: forgefake.OpenPull(t)}}
	reg := prRegistry(t, st, fake)
	out, err := runPR(t, reg, "reply", "--name", "alpha", "--thread", "PRRT_1", "--body", "done in abc123")
	if err != nil {
		t.Fatalf("reply: %v", err)
	}
	if fake.replies["PRRT_1"] != "done in abc123" || !strings.Contains(out, "#42") {
		t.Fatalf("replies = %v, out = %q, want the body on PRRT_1 and #42 named", fake.replies, out)
	}
	if _, err := runPR(t, reg, "reply", "--name", "alpha", "--thread", "PRRT_1", "--body", " "); err == nil {
		t.Fatal("an empty reply was sent")
	}
}

func TestOpenedIssueIsLinkedToItsSessionBeforeItsFirstRead(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	reg := prRegistry(t, st, &writingIssueForge{})

	if _, err := runIssue(t, reg, "open", "--name", "alpha", "--title", "Crash"); err != nil {
		t.Fatalf("open: %v", err)
	}
	claims := st.IssueClaims()
	if len(claims) != 1 || claims[0].Repo != forgefake.Repo(t).String() || claims[0].Number != 9 || claims[0].Session != "alpha" {
		t.Fatalf("claims = %+v, want #9 of the repository taken by alpha", claims)
	}
}

func TestOpenedIssueSaysSoWhenItCannotBeLinkedToTheSession(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	if _, err := st.ClaimIssue(forgefake.Repo(t).String(), 9, "beta"); err != nil {
		t.Fatal(err)
	}
	reg := prRegistry(t, st, &writingIssueForge{})

	out, err := runIssue(t, reg, "open", "--name", "alpha", "--title", "Crash")
	if err != nil {
		t.Fatalf("open of a created issue failed: %v", err)
	}
	const url = "https://forge.example.test/acme/widget/issues/9"
	want := englishText(t, clitext.SessionIssueOpenedUnlinked, clitext.Params{clitext.ParamNumber: 9, clitext.ParamURL: url})
	if out != want {
		t.Fatalf("output = %q, want the unlinked form %q", out, want)
	}
	if _, linked := st.IssueClaimOf("alpha"); linked {
		t.Fatal("alpha is linked to an issue it could not take")
	}
}
