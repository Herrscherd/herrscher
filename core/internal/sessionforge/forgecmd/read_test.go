package forgecmd_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	contractsforge "github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"
	"github.com/Herrscherd/herrscher/core/internal/reviewloop"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func inboxState(t *testing.T) *state.State {
	t.Helper()
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"alpha", "beta", "gamma", "delta", "epsilon"} {
		if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: name, ChannelID: "chan-" + name, Dir: t.TempDir()}, nil); err != nil {
			t.Fatal(err)
		}
	}
	added, removed := 0, 4
	records := map[string]forge.PullRequestRecord{
		"alpha":   {Number: 11, State: contracts.PullRequestOpen, URL: "https://forge.example.test/acme/widget/pull/11", HeadSHA: inboxHeadSHA, Merge: contractsforge.MergeStateClean, Checks: contracts.ChecksPassed, Author: "alice-bot", LatestReview: "review-2", Added: &added, Removed: &removed},
		"beta":    {Number: 12, State: contracts.PullRequestOpen, Draft: true, Merge: contractsforge.MergeStateDraft},
		"gamma":   {Number: 13, State: contracts.PullRequestClosed, Merge: contractsforge.MergeStateClean},
		"epsilon": {Number: 15, State: contracts.PullRequestOpen, Merge: contractsforge.MergeStateBlocked, Author: "alice-bot"},
	}
	for name := range records {
		if err := st.RecordPullRequest(name, records[name]); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.RecordPullRequestReviewers("alpha", forge.PullRequestReviewers{Known: true}); err != nil {
		t.Fatal(err)
	}
	return st
}

type fileLocation struct {
	Host    string `json:"host"`
	Session string `json:"session"`
	Path    string `json:"path"`
	Line    int    `json:"line"`
}

type inboxRow struct {
	Host       string `json:"host"`
	Session    string `json:"session"`
	Number     int    `json:"number"`
	Author     string `json:"author"`
	AwaitsUser bool   `json:"awaitsUser"`
}

func TestPRInboxListsOpenRecordedPullRequestsAwaitingTheUserFirst(t *testing.T) {
	st := inboxState(t)
	reg := prRegistryWithOpener(t, st, refusingOpener(t))

	out, err := runPR(t, reg, "inbox", "--json")
	if err != nil {
		t.Fatalf("inbox: %v", err)
	}
	var rows []inboxRow
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("inbox %q does not decode: %v", out, err)
	}
	want := []inboxRow{
		{Host: fleet.Local, Session: "alpha", Number: 11, Author: "alice-bot", AwaitsUser: true},
		{Host: fleet.Local, Session: "beta", Number: 12, AwaitsUser: false},
		{Host: fleet.Local, Session: "epsilon", Number: 15, Author: "alice-bot", AwaitsUser: false},
	}
	if len(rows) != len(want) {
		t.Fatalf("inbox rows = %+v, want %+v", rows, want)
	}
	for index := range want {
		if rows[index] != want[index] {
			t.Fatalf("inbox row %d = %+v, want %+v", index, rows[index], want[index])
		}
	}
}

const inboxHeadSHA = "89abcdef0123456789abcdef0123456789abcdef"

func TestPRInboxGivesTheRecordedHeadSHAOnlyWhenTheRecordHoldsOne(t *testing.T) {
	st := inboxState(t)
	reg := prRegistryWithOpener(t, st, refusingOpener(t))

	out, err := runPR(t, reg, "inbox", "--json")
	if err != nil {
		t.Fatalf("inbox: %v", err)
	}
	var rows []struct {
		Session string  `json:"session"`
		HeadSHA *string `json:"headSha"`
	}
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("inbox %q does not decode: %v", out, err)
	}
	var alpha, beta *string
	for _, row := range rows {
		switch row.Session {
		case "alpha":
			alpha = row.HeadSHA
		case "beta":
			beta = row.HeadSHA
		}
	}
	if alpha == nil || *alpha != inboxHeadSHA {
		t.Fatalf("alpha headSha = %v, want %s", alpha, inboxHeadSHA)
	}
	if beta != nil {
		t.Fatalf("beta has no recorded head but headSha = %s", *beta)
	}
}

func TestPRInboxGivesTheLineCountsOnlyWhenTheRecordHoldsThem(t *testing.T) {
	st := inboxState(t)
	out, err := runPR(t, prRegistryWithOpener(t, st, refusingOpener(t)), "inbox", "--json")
	if err != nil {
		t.Fatalf("inbox: %v", err)
	}
	var rows []struct {
		Session string `json:"session"`
		Added   *int   `json:"added"`
		Removed *int   `json:"removed"`
	}
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("inbox %q does not decode: %v", out, err)
	}
	for _, row := range rows {
		switch row.Session {
		case "alpha":
			if row.Added == nil || *row.Added != 0 || row.Removed == nil || *row.Removed != 4 {
				t.Fatalf("alpha counts = %v/%v, want 0 and 4 as recorded (output %s)", row.Added, row.Removed, out)
			}
		case "beta":
			if row.Added != nil || row.Removed != nil {
				t.Fatalf("beta has no recorded counts but reports %v/%v (output %s)", row.Added, row.Removed, out)
			}
		}
	}
}

func TestPRInboxIsEmptyWithoutAnOpenRecordedPullRequest(t *testing.T) {
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	reg := prRegistryWithOpener(t, st, refusingOpener(t))

	out, err := runPR(t, reg, "inbox", "--json")
	if err != nil {
		t.Fatalf("inbox: %v", err)
	}
	if out != "[]" {
		t.Fatalf("inbox = %q, want an empty array", out)
	}
}

func TestPRRecordKeepsTheAuthorOfThePullRequest(t *testing.T) {
	pull := contractsforge.PullRequest{Ref: mustRef(t), Author: contractsforge.Actor{Login: "alice-bot"}}
	if got := forge.NewPullRequestRecord(forgefake.Number, pull).Author; got != "alice-bot" {
		t.Fatalf("author = %q, want alice-bot", got)
	}
}

func mustRef(t *testing.T) contractsforge.PullRequestRef {
	t.Helper()
	ref, err := contractsforge.NewPullRequestRef(forgefake.Repo(t), forgefake.Number)
	if err != nil {
		t.Fatal(err)
	}
	return ref
}

func TestPRFileResolvesAFileOfTheWorktreeWithItsLine(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	if err := os.MkdirAll(filepath.Join(dir, "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pkg", "a.go"), []byte(strings.Repeat("package pkg\n", 7)), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := prRegistryWithOpener(t, sessionforgetest.State(t, dir, ""), refusingOpener(t))

	out, err := runPR(t, reg, "file", "--name", "alpha", "--path", "pkg/a.go", "--line", "7", "--json")
	if err != nil {
		t.Fatalf("file: %v", err)
	}
	var view fileLocation
	if err = json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("file %q does not decode: %v", out, err)
	}
	if view.Path != "pkg/a.go" || view.Line != 7 || view.Host != fleet.Local || view.Session != "alpha" {
		t.Fatalf("file view = %+v", view)
	}
	if strings.Contains(out, dir) {
		t.Fatalf("file output %q names the absolute worktree %q", out, dir)
	}
}

func TestPRFileDefaultsToTheFirstLine(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("package a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := prRegistryWithOpener(t, sessionforgetest.State(t, dir, ""), refusingOpener(t))

	out, err := runPR(t, reg, "file", "--name", "alpha", "--path", "a.go", "--json")
	if err != nil {
		t.Fatalf("file: %v", err)
	}
	var view fileLocation
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatal(err)
	}
	if view.Line != 1 {
		t.Fatalf("line = %d, want 1", view.Line)
	}
}

func TestPRFileRefusesPathsThatLeaveTheWorktree(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "link.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(dir, "outdir")); err != nil {
		t.Fatal(err)
	}
	reg := prRegistryWithOpener(t, sessionforgetest.State(t, dir, ""), refusingOpener(t))

	for _, path := range []string{"../secret.txt", "/etc/passwd", "link.txt", "outdir/secret.txt", "missing.go", ""} {
		if _, err := runPR(t, reg, "file", "--name", "alpha", "--path", path, "--json"); err == nil {
			t.Fatalf("file %q was resolved, want a refusal", path)
		}
	}
}

func TestPRFileRefusesALineBelowOne(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("package a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := prRegistryWithOpener(t, sessionforgetest.State(t, dir, ""), refusingOpener(t))

	for _, line := range []string{"0", "-3", "x"} {
		if _, err := runPR(t, reg, "file", "--name", "alpha", "--path", "a.go", "--line", line, "--json"); err == nil {
			t.Fatalf("line %q was accepted", line)
		}
	}
}

func TestPRFileRefusesADirectory(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	if err := os.MkdirAll(filepath.Join(dir, "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	reg := prRegistryWithOpener(t, sessionforgetest.State(t, dir, ""), refusingOpener(t))

	_, err := runPR(t, reg, "file", "--name", "alpha", "--path", "pkg", "--json")
	if !errors.Is(err, sessionforge.ErrFileDirectory) {
		t.Fatalf("file on a directory: err = %v, want the directory refusal", err)
	}
}

func TestPRFileReportsAMissingFileApartFromAnOutsidePath(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	reg := prRegistryWithOpener(t, sessionforgetest.State(t, dir, ""), refusingOpener(t))

	_, err := runPR(t, reg, "file", "--name", "alpha", "--path", "missing.go", "--json")
	if !errors.Is(err, sessionforge.ErrFileMissing) {
		t.Fatalf("file missing.go: err = %v, want the missing-file refusal", err)
	}
	_, err = runPR(t, reg, "file", "--name", "alpha", "--path", "../missing.go", "--json")
	if !errors.Is(err, sessionforge.ErrFileOutside) {
		t.Fatalf("file ../missing.go: err = %v, want the outside refusal", err)
	}
}

func TestPRFileRefusesALineBeyondTheEndOfTheFile(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("package a\nfunc a() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.go"), []byte("package b\nfunc b() {}"), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := prRegistryWithOpener(t, sessionforgetest.State(t, dir, ""), refusingOpener(t))

	cases := []struct {
		path, line string
		refused    bool
	}{
		{"a.go", "2", false},
		{"a.go", "3", true},
		{"b.go", "2", false},
		{"b.go", "3", true},
		{"a.go", "1", false},
	}
	for _, tc := range cases {
		_, err := runPR(t, reg, "file", "--name", "alpha", "--path", tc.path, "--line", tc.line, "--json")
		if refused := err != nil; refused != tc.refused {
			t.Fatalf("file %s line %s: refused = %v (err %v), want %v", tc.path, tc.line, refused, err, tc.refused)
		}
	}
}

func TestPRCommentsFlagTheTrustedReviewers(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	fake := &forgefake.Fake{
		Pull: forgefake.OpenPull(t),
		ThreadPages: [][]contractsforge.ReviewThread{{
			{Path: "open.go", Line: 2, Comments: []contractsforge.ReviewComment{{Author: contractsforge.Actor{Login: "bo"}, Body: "fix"}, {Author: contractsforge.Actor{Login: "stranger"}, Body: "hi"}}},
		}},
	}
	sessionforgetest.RegisterForgeHost(t)
	needs := commandNeeds(sessionforgetest.Needs(st, fake))
	needs.Trust = func() reviewloop.Trust { return reviewloop.NewTrust(map[string]bool{"bo": true}) }

	out, err := runPR(t, mounted(t, needs), "comments", "--name", "alpha", "--json")
	if err != nil {
		t.Fatalf("comments: %v", err)
	}
	var threads []struct {
		Comments []struct {
			Reviewer bool `json:"reviewer"`
		} `json:"comments"`
	}
	if err := json.Unmarshal([]byte(out), &threads); err != nil {
		t.Fatal(err)
	}
	comments := threads[0].Comments
	if !comments[0].Reviewer || comments[1].Reviewer {
		t.Fatalf("reviewer flags = %v, %v, want true then false", comments[0].Reviewer, comments[1].Reviewer)
	}
}
