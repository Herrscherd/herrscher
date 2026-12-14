package host

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/forgeport"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const reviewHeadSHA = "0123456789abcdef0123456789abcdef01234567"

type reviewerPRForge struct {
	*fakePRForge
	contracts.ForgeReviewer

	marked    []contracts.PullRequestRef
	resolved  []contracts.ThreadRef
	commented []contracts.LineComment
	err       error
}

func (f *reviewerPRForge) MarkReadyForReview(_ context.Context, ref contracts.PullRequestRef) error {
	f.marked = append(f.marked, ref)
	return f.err
}

func (f *reviewerPRForge) ResolveThread(_ context.Context, thread contracts.ThreadRef) error {
	f.resolved = append(f.resolved, thread)
	return f.err
}

func (f *reviewerPRForge) CommentOnLine(_ context.Context, comment contracts.LineComment) error {
	f.commented = append(f.commented, comment)
	return f.err
}

type reviewVerb struct {
	name string
	args []string
}

func reviewVerbs() []reviewVerb {
	return []reviewVerb{
		{name: "ready", args: []string{verbPRReady, "--name", "alpha"}},
		{name: "resolve", args: []string{verbPRResolve, "--name", "alpha", "--thread", "t"}},
		{name: "comment-line", args: []string{verbPRCommentLine, "--name", "alpha", "--path", "a.go", "--line", "3", "--body", "b"}},
	}
}

func recordReviewedPR(t *testing.T, st *state.State, head string) {
	t.Helper()
	if err := st.RecordPullRequest("alpha", state.PullRequestRecord{Number: prTestNumber, State: contracts.PullRequestOpen, HeadSHA: head}); err != nil {
		t.Fatal(err)
	}
}

func TestReviewVerbsReachTheForgeAndReportTheirOutcome(t *testing.T) {
	dir := prFixtureRepo(t)
	st := prState(t, dir, "")
	recordReviewedPR(t, st, reviewHeadSHA)
	forgeClient := &reviewerPRForge{fakePRForge: &fakePRForge{}}
	reg := newPRRegistryWithGate(t, st, coveringGate(t, prFixtureRepository), countingOpener(forgeClient, new(int)))

	if got, err := runPR(t, reg, verbPRReady, "--name", "alpha"); err != nil || got != endText(t, clitext.SessionPRMarkedReady, clitext.Params{clitext.ParamNumber: prTestNumber}) {
		t.Fatalf("ready = %q, %v", got, err)
	}
	if len(forgeClient.marked) != 1 || forgeClient.marked[0].Number() != prTestNumber {
		t.Fatalf("ready marked %+v, want pull request %d once", forgeClient.marked, prTestNumber)
	}

	if got, err := runPR(t, reg, verbPRResolve, "--name", "alpha", "--thread", "thread-7"); err != nil || got != endText(t, clitext.SessionPRThreadResolved, clitext.Params{clitext.ParamNumber: prTestNumber}) {
		t.Fatalf("resolve = %q, %v", got, err)
	}
	if len(forgeClient.resolved) != 1 || forgeClient.resolved[0].ID() != "thread-7" {
		t.Fatalf("resolve asked the forge for %+v, want thread-7 once", forgeClient.resolved)
	}

	if got, err := runPR(t, reg, verbPRCommentLine, "--name", "alpha", "--path", "pkg/a.go", "--line", "12", "--side", sideLeft, "--body", "trop long"); err != nil || got != endText(t, clitext.SessionPRLineCommented, clitext.Params{clitext.ParamNumber: prTestNumber, clitext.ParamPath: "pkg/a.go", clitext.ParamLine: 12}) {
		t.Fatalf("comment-line = %q, %v", got, err)
	}
	if len(forgeClient.commented) != 1 {
		t.Fatalf("comment-line posted %d comments, want 1", len(forgeClient.commented))
	}
	comment := forgeClient.commented[0]
	if comment.Path() != "pkg/a.go" || comment.Line() != 12 || comment.Side() != contracts.DiffSideLeft || comment.Head().String() != reviewHeadSHA || comment.Body() != "trop long" {
		t.Fatalf("comment-line posted %+v, want pkg/a.go:12 left at the recorded head", comment)
	}
}

func TestReviewVerbsDefaultToTheRightSide(t *testing.T) {
	dir := prFixtureRepo(t)
	st := prState(t, dir, "")
	recordReviewedPR(t, st, reviewHeadSHA)
	forgeClient := &reviewerPRForge{fakePRForge: &fakePRForge{}}
	reg := newPRRegistryWithGate(t, st, coveringGate(t, prFixtureRepository), countingOpener(forgeClient, new(int)))

	if _, err := runPR(t, reg, verbPRCommentLine, "--name", "alpha", "--path", "a.go", "--line", "3", "--body", "b"); err != nil {
		t.Fatal(err)
	}
	if len(forgeClient.commented) != 1 || forgeClient.commented[0].Side() != contracts.DiffSideRight {
		t.Fatalf("comment-line without --side posted %+v, want the right side", forgeClient.commented)
	}
}

func TestReviewVerbsRefuseARedirectedOriginBeforeAskingIt(t *testing.T) {
	for _, verb := range reviewVerbs() {
		for _, tc := range redirectCases() {
			t.Run(verb.name+"/"+tc.name, func(t *testing.T) {
				dir, bare, decoy := redirectFixture(t)
				tc.setup(t, dir, bare, decoy)
				trace := traceGit(t)
				st := endState(t, filepath.Join(t.TempDir(), "state.json"), dir)
				recordReviewedPR(t, st, reviewHeadSHA)
				gate := &recordingGate{inner: coveringGate(t, prFixtureRepository)}
				opened := 0
				_, err := runPR(t, redirectRegistry(t, st, gate, &opened), verb.args...)
				if want := endText(t, clitext.SessionPRRedirected, nil); err == nil || err.Error() != want {
					t.Fatalf("%s through a redirected origin = %v, want %q", verb.name, err, want)
				}
				if len(gate.calls) != 0 || opened != 0 {
					t.Fatalf("%s through a redirected origin asked the gate %d times and opened the forge %d times, want 0 and 0", verb.name, len(gate.calls), opened)
				}
				requireNoContact(t, trace)
			})
		}
	}
}

func TestReviewVerbsSayTheHeadMovedInsteadOfRetrying(t *testing.T) {
	for _, verb := range reviewVerbs() {
		t.Run(verb.name, func(t *testing.T) {
			dir := prFixtureRepo(t)
			st := prState(t, dir, "")
			recordReviewedPR(t, st, reviewHeadSHA)
			forgeClient := &reviewerPRForge{fakePRForge: &fakePRForge{}, err: fmt.Errorf("pull request moved: %w", contracts.ErrHeadMoved)}
			reg := newPRRegistryWithGate(t, st, coveringGate(t, prFixtureRepository), countingOpener(forgeClient, new(int)))

			_, err := runPR(t, reg, verb.args...)
			want := endText(t, clitext.SessionPRHeadStale, clitext.Params{clitext.ParamName: "alpha", clitext.ParamNumber: prTestNumber})
			if err == nil || err.Error() != want {
				t.Fatalf("%s after a moved head = %v, want %q", verb.name, err, want)
			}
			if calls := len(forgeClient.marked) + len(forgeClient.resolved) + len(forgeClient.commented); calls != 1 {
				t.Fatalf("%s after a moved head reached the forge %d times, want once with no retry", verb.name, calls)
			}
		})
	}
}

func TestCommentLineRefusesAnUnknownHeadBeforeAnyWrite(t *testing.T) {
	dir := prFixtureRepo(t)
	st := prState(t, dir, "")
	recordReviewedPR(t, st, "")
	forgeClient := &reviewerPRForge{fakePRForge: &fakePRForge{}}
	reg := newPRRegistryWithGate(t, st, coveringGate(t, prFixtureRepository), countingOpener(forgeClient, new(int)))

	_, err := runPR(t, reg, verbPRCommentLine, "--name", "alpha", "--path", "a.go", "--line", "3", "--body", "b")
	if want := endText(t, clitext.SessionPRHeadStale, clitext.Params{clitext.ParamName: "alpha", clitext.ParamNumber: prTestNumber}); err == nil || err.Error() != want {
		t.Fatalf("comment-line without a known head = %v, want %q", err, want)
	}
	if len(forgeClient.commented) != 0 {
		t.Fatalf("comment-line without a known head posted %d comments, want 0", len(forgeClient.commented))
	}
}

func TestReviewVerbsRefuseAForgeWithoutReviewSupport(t *testing.T) {
	for _, verb := range reviewVerbs() {
		t.Run(verb.name, func(t *testing.T) {
			dir := prFixtureRepo(t)
			st := prState(t, dir, "")
			recordReviewedPR(t, st, reviewHeadSHA)
			reg := newPRRegistryWithGate(t, st, coveringGate(t, prFixtureRepository), countingOpener(&fakePRForge{}, new(int)))

			_, err := runPR(t, reg, verb.args...)
			if want := endText(t, clitext.SessionPRReviewUnsupported, clitext.Params{clitext.ParamForge: forgeport.Name()}); err == nil || err.Error() != want {
				t.Fatalf("%s on a forge without review = %v, want %q", verb.name, err, want)
			}
		})
	}
}

func TestCommentLineRefusesBadSideAndLineBeforeAnyWrite(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{name: "side", args: []string{"--side", "up", "--line", "3"}, want: endText(t, clitext.SessionPRBadSide, clitext.Params{clitext.ParamValue: "up"})},
		{name: "line zero", args: []string{"--line", "0"}, want: endText(t, clitext.SessionPRBadLine, clitext.Params{clitext.ParamValue: "0"})},
		{name: "line text", args: []string{"--line", "three"}, want: endText(t, clitext.SessionPRBadLine, clitext.Params{clitext.ParamValue: "three"})},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := prFixtureRepo(t)
			st := prState(t, dir, "")
			recordReviewedPR(t, st, reviewHeadSHA)
			forgeClient := &reviewerPRForge{fakePRForge: &fakePRForge{}}
			gate := &recordingGate{inner: coveringGate(t, prFixtureRepository)}
			reg := newPRRegistryWithGate(t, st, gate, countingOpener(forgeClient, new(int)))

			args := append([]string{verbPRCommentLine, "--name", "alpha", "--path", "a.go", "--body", "b"}, tc.args...)
			if _, err := runPR(t, reg, args...); err == nil || err.Error() != tc.want {
				t.Fatalf("comment-line = %v, want %q", err, tc.want)
			}
			if len(gate.calls) != 0 || len(forgeClient.commented) != 0 {
				t.Fatalf("bad input asked the gate %d times and posted %d comments, want 0 and 0", len(gate.calls), len(forgeClient.commented))
			}
		})
	}
}
