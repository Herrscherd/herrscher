package forgecmd_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	contractsforge "github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/forgeport"
	"github.com/Herrscherd/herrscher/core/internal/checkout"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
)

func TestPROpenRecordsTheNumberAndOpensFromThePushedBranch(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	fake := &forgefake.Fake{Pull: forgefake.OpenPull(t)}
	reg := prRegistry(t, st, fake)

	out, err := runPR(t, reg, "open", "--name", "alpha", "--title", "Titre")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if !strings.Contains(out, "#42") {
		t.Fatalf("open output %q does not name pull request #42", out)
	}
	if len(fake.Opened) != 1 {
		t.Fatalf("forge opened %d pull requests, want 1", len(fake.Opened))
	}
	draft := fake.Opened[0]
	if draft.Head != "feat" || draft.Base != "master" || draft.Title != "Titre" || draft.Repo.String() != forgefake.Repo(t).String() {
		t.Fatalf("draft = %+v, want head feat, base master (origin default), title Titre on acme/widget", draft)
	}
	sess, _ := st.FindSession("alpha")
	if sess.PullRequest != 42 {
		t.Fatalf("recorded pull request = %d, want 42", sess.PullRequest)
	}
}

func TestPROpenRefusesASessionThatAlreadyHasAPullRequest(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 7, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	fake := &forgefake.Fake{Pull: forgefake.OpenPull(t)}
	reg := prRegistry(t, st, fake)

	_, err := runPR(t, reg, "open", "--name", "alpha", "--title", "Titre", "--base", "master")
	if !errors.Is(err, forge.ErrPullRequestRecorded) {
		t.Fatalf("open on a recorded session = %v, want ErrPullRequestRecorded", err)
	}
	if !strings.Contains(err.Error(), "already has pull request #7") {
		t.Fatalf("error %q does not name the recorded pull request", err)
	}
	if len(fake.Opened) != 0 {
		t.Fatalf("forge opened a second pull request, want none")
	}
}

func TestPROpenRefusesAnUnpushedBranch(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	sessionforgetest.Commit(t, dir, "v3\n")
	st := sessionforgetest.State(t, dir, "")
	fake := &forgefake.Fake{Pull: forgefake.OpenPull(t)}
	reg := prRegistry(t, st, fake)

	_, err := runPR(t, reg, "open", "--name", "alpha", "--title", "Titre", "--base", "master")
	if err == nil || !strings.Contains(err.Error(), "branch feat is not pushed") {
		t.Fatalf("open with an unpushed commit = %v, want a refusal naming branch feat", err)
	}
	if len(fake.Opened) != 0 {
		t.Fatalf("forge opened a pull request for an unpushed branch")
	}
	sess, _ := st.FindSession("alpha")
	if sess.PullRequest != 0 {
		t.Fatalf("recorded pull request = %d after a refusal, want none", sess.PullRequest)
	}
}

func TestPROpenRefusesAnOriginOffTheForge(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	sessionforgetest.Git(t, dir, "remote", "set-url", checkout.OriginRemote, "https://other.example.test/acme/widget.git")
	st := sessionforgetest.State(t, dir, "")
	fake := &forgefake.Fake{Pull: forgefake.OpenPull(t)}
	reg := prRegistry(t, st, fake)

	_, err := runPR(t, reg, "open", "--name", "alpha", "--title", "Titre", "--base", "master")
	if !errors.Is(err, contractsforge.ErrWrongHost) {
		t.Fatalf("open on a gitbox origin = %v, want forge.ErrWrongHost", err)
	}
	if !strings.Contains(err.Error(), "forge.example.test") {
		t.Fatalf("error %q does not name the forge host", err)
	}
	if len(fake.Opened) != 0 {
		t.Fatalf("forge opened a pull request on a foreign host")
	}
}

func TestPROpenFailsWhenNoForgePluginIsBuilt(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	missing := func(context.Context, contracts.ForgeHost, contractsforge.Credentials) (contractsforge.Forge, error) {
		return nil, forgeport.ErrNoPlugin
	}
	reg := prRegistryWithOpener(t, st, missing)

	_, err := runPR(t, reg, "open", "--name", "alpha", "--title", "Titre", "--base", "master")
	if !errors.Is(err, forgeport.ErrNoPlugin) {
		t.Fatalf("open without a plugin = %v, want ErrNoPlugin", err)
	}
	if !strings.Contains(err.Error(), "no forge plugin is built in") {
		t.Fatalf("error %q does not say the plugin is missing", err)
	}
}

func TestPRStatusWithoutAPullRequestSaysHowToOpenOne(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	reg := prRegistry(t, st, &forgefake.Fake{})

	_, err := runPR(t, reg, "status", "--name", "alpha")
	if err == nil || !strings.Contains(err.Error(), "session alpha has no pull request, run session pr open") {
		t.Fatalf("status without a pull request = %v, want the run-open hint", err)
	}
}

func TestPRForgeNotConnectedNamesTheRemedy(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	reg := prRegistry(t, st, &forgefake.Fake{PullErr: contractsforge.ErrNotConnected})

	_, err := runPR(t, reg, "status", "--name", "alpha")
	if !errors.Is(err, contractsforge.ErrNotConnected) {
		t.Fatalf("status = %v, want forge.ErrNotConnected kept matchable", err)
	}
	if !strings.Contains(err.Error(), "herrscher connect ") {
		t.Fatalf("error %q does not name the remedy", err)
	}
}

func TestPRRateLimitedNamesTheResetTime(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	reset := time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC)
	reg := prRegistry(t, st, &forgefake.Fake{PullErr: &contractsforge.RateLimitedError{Reset: reset}})

	_, err := runPR(t, reg, "status", "--name", "alpha")
	var limited *contractsforge.RateLimitedError
	if !errors.As(err, &limited) {
		t.Fatalf("status = %v, want forge.RateLimitedError kept matchable", err)
	}
	if !strings.Contains(err.Error(), "2026-11-24T10:00:00Z") {
		t.Fatalf("error %q does not name the reset time", err)
	}
}

func TestPRChecksReadsEveryPageInOrder(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	fake := &forgefake.Fake{
		Pull: forgefake.OpenPull(t),
		CheckPages: [][]contractsforge.Check{
			{{Name: "unit", Status: contractsforge.CheckCompleted, Conclusion: contractsforge.ConclusionSuccess}},
			{{Name: "lint", Status: contractsforge.CheckCompleted, Conclusion: contractsforge.ConclusionFailure}},
		},
	}
	reg := prRegistry(t, st, fake)

	out, err := runPR(t, reg, "checks", "--name", "alpha", "--json")
	if err != nil {
		t.Fatalf("checks: %v", err)
	}
	var checks []checkJSON
	if err := json.Unmarshal([]byte(out), &checks); err != nil {
		t.Fatalf("checks --json %q does not decode: %v", out, err)
	}
	want := []checkJSON{
		{Name: "unit", Status: contractsforge.CheckCompleted.String(), Conclusion: contractsforge.ConclusionSuccess.String()},
		{Name: "lint", Status: contractsforge.CheckCompleted.String(), Conclusion: contractsforge.ConclusionFailure.String()},
	}
	if !slices.Equal(checks, want) {
		t.Fatalf("checks = %+v, want %+v in page order", checks, want)
	}
}

func TestPRChecksRefusesMoreThanTheBoundedPages(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	pages := make([][]contractsforge.Check, forge.MaxPages+1)
	for index := range pages {
		pages[index] = []contractsforge.Check{{Name: "check", Status: contractsforge.CheckCompleted}}
	}
	fake := &forgefake.Fake{Pull: forgefake.OpenPull(t), CheckPages: pages}
	reg := prRegistry(t, st, fake)

	_, err := runPR(t, reg, "checks", "--name", "alpha")
	if !errors.Is(err, forge.ErrTooManyPages) {
		t.Fatalf("checks over %d pages = %v, want forge.ErrTooManyPages", forge.MaxPages, err)
	}
}

func TestPRCommentsListsUnresolvedThreadsFirst(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	fake := &forgefake.Fake{
		Pull: forgefake.OpenPull(t),
		ThreadPages: [][]contractsforge.ReviewThread{{
			{Path: "resolved.go", Line: 1, Resolved: true, Comments: []contractsforge.ReviewComment{{Author: contractsforge.Actor{Login: "ana"}, Body: "done"}}},
			{Path: "open.go", Line: 2, Comments: []contractsforge.ReviewComment{{Author: contractsforge.Actor{Login: "bo"}, Body: "fix this"}}},
		}},
	}
	reg := prRegistry(t, st, fake)

	out, err := runPR(t, reg, "comments", "--name", "alpha", "--json")
	if err != nil {
		t.Fatalf("comments: %v", err)
	}
	var threads []threadJSON
	if err := json.Unmarshal([]byte(out), &threads); err != nil {
		t.Fatalf("comments --json %q does not decode: %v", out, err)
	}
	if len(threads) != 2 || threads[0].Path != "open.go" || threads[0].Resolved || threads[1].Path != "resolved.go" || !threads[1].Resolved {
		t.Fatalf("threads = %+v, want open.go unresolved then resolved.go resolved", threads)
	}
}

func TestPRCommentsAreSanitized(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	fake := &forgefake.Fake{
		Pull: forgefake.OpenPull(t),
		ThreadPages: [][]contractsforge.ReviewThread{{
			{Path: "main.go", Line: 3, Comments: []contractsforge.ReviewComment{{Author: contractsforge.Actor{Login: "eve"}, Body: "\x1b[31mred\x1b[0m"}}},
		}},
	}
	reg := prRegistry(t, st, fake)

	out, err := runPR(t, reg, "comments", "--name", "alpha")
	if err != nil {
		t.Fatalf("comments: %v", err)
	}
	if strings.Contains(out, "\x1b") {
		t.Fatalf("comments output %q carries a raw escape sequence", out)
	}
}

func TestPRCommentsReadInTheSessionLanguage(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "fr")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	fake := &forgefake.Fake{
		Pull: forgefake.OpenPull(t),
		ThreadPages: [][]contractsforge.ReviewThread{{
			{Path: "main.go", Line: 3, Comments: []contractsforge.ReviewComment{{Author: contractsforge.Actor{Login: "eve"}, Body: "merci"}}},
		}},
	}
	reg := prRegistry(t, st, fake)

	out, err := runPR(t, reg, "comments", "--name", "alpha")
	if err != nil {
		t.Fatalf("comments: %v", err)
	}
	if !strings.Contains(out, "non résolu") {
		t.Fatalf("comments output %q is not in French for a French session", out)
	}
}
