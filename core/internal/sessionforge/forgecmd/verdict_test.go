package forgecmd_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	contractsforge "github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/forgeport"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	verdictRecordedHead  = "1111111111111111111111111111111111111111"
	verdictMovedHead     = "2222222222222222222222222222222222222222"
	verdictConfirmedHead = "3333333333333333333333333333333333333333"
)

type fakeReviewForge struct {
	forgefake.Fake

	reviews    []contractsforge.ReviewSubmission
	merges     []contractsforge.PullRequestMerge
	marked     []contractsforge.PullRequestRef
	resolved   []contractsforge.ThreadRef
	commented  []contractsforge.LineComment
	attempts   int
	reads      int
	reviewErr  error
	mergeErr   error
	writeErr   error
	afterMerge func()
}

var _ contractsforge.Reviewer = (*fakeReviewForge)(nil)

func (f *fakeReviewForge) PullRequest(ctx context.Context, ref contractsforge.PullRequestRef, revision contractsforge.Revision) (contractsforge.PullRequest, error) {
	f.reads++
	return f.Fake.PullRequest(ctx, ref, revision)
}

func (f *fakeReviewForge) MarkReadyForReview(_ context.Context, ref contractsforge.PullRequestRef) error {
	f.attempts++
	if f.writeErr != nil {
		return f.writeErr
	}
	f.marked = append(f.marked, ref)
	return nil
}

func (f *fakeReviewForge) CommentOnLine(_ context.Context, comment contractsforge.LineComment) error {
	f.attempts++
	if f.writeErr != nil {
		return f.writeErr
	}
	f.commented = append(f.commented, comment)
	return nil
}

func (f *fakeReviewForge) ResolveThread(_ context.Context, thread contractsforge.ThreadRef) error {
	f.attempts++
	if f.writeErr != nil {
		return f.writeErr
	}
	f.resolved = append(f.resolved, thread)
	return nil
}

func (f *fakeReviewForge) SubmitReview(_ context.Context, review contractsforge.ReviewSubmission) error {
	f.attempts++
	if f.reviewErr != nil {
		return f.reviewErr
	}
	f.reviews = append(f.reviews, review)
	return nil
}

func (f *fakeReviewForge) MergeAtHead(_ context.Context, merge contractsforge.PullRequestMerge) error {
	f.attempts++
	if f.mergeErr != nil {
		return f.mergeErr
	}
	f.merges = append(f.merges, merge)
	if f.afterMerge != nil {
		f.afterMerge()
	}
	return nil
}

func reviewFake(t *testing.T) *fakeReviewForge {
	t.Helper()
	pull := forgefake.OpenPull(t)
	pull.HeadSHA = mustCommitSHA(t, verdictRecordedHead)
	return &fakeReviewForge{Fake: forgefake.Fake{Pull: pull}}
}

func mustCommitSHA(t *testing.T, text string) contractsforge.CommitSHA {
	t.Helper()
	sha, err := contractsforge.ParseCommitSHA(text)
	if err != nil {
		t.Fatal(err)
	}
	return sha
}

func verdictSession(t *testing.T, head string) *state.State {
	t.Helper()
	st := sessionforgetest.State(t, sessionforgetest.Clone(t), "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestOpen, HeadSHA: head}); err != nil {
		t.Fatal(err)
	}
	return st
}

func verdictRegistry(t *testing.T, st *state.State, client contractsforge.Forge) *cli.Registry {
	t.Helper()
	return newPRRegistryWithGate(t, st, &recordingGate{}, sessionforgetest.Opener(client))
}

func requireOneReview(t *testing.T, fake *fakeReviewForge, verdict contractsforge.ReviewVerdict, body string, head ...string) {
	t.Helper()
	if len(fake.reviews) != 1 {
		t.Fatalf("reviews submitted = %d, want 1", len(fake.reviews))
	}
	wantHead := verdictRecordedHead
	if len(head) > 0 {
		wantHead = head[0]
	}
	review := fake.reviews[0]
	if review.Verdict() != verdict || review.Body() != body || review.Head().String() != wantHead || review.Ref().Number() != forgefake.Number {
		t.Fatalf("review = verdict %v body %q head %s number %d, want verdict %v body %q head %s number %d", review.Verdict(), review.Body(), review.Head(), review.Ref().Number(), verdict, body, wantHead, forgefake.Number)
	}
}

func TestApproveSubmitsAnApprovalOnTheRecordedHead(t *testing.T) {
	fake := reviewFake(t)
	out, err := runPR(t, verdictRegistry(t, verdictSession(t, verdictRecordedHead), fake), "approve", "--name", "alpha", "--confirm", verdictRecordedHead)
	if err != nil {
		t.Fatal(err)
	}
	if want := englishText(t, clitext.SessionPRApproved, clitext.Params{clitext.ParamNumber: forgefake.Number}); strings.TrimSpace(out) != want {
		t.Fatalf("approve output = %q, want %q", out, want)
	}
	requireOneReview(t, fake, contractsforge.ReviewVerdictApprove, "")
}

func TestRequestChangesSubmitsTheReviewWithItsText(t *testing.T) {
	fake := reviewFake(t)
	out, err := runPR(t, verdictRegistry(t, verdictSession(t, verdictRecordedHead), fake), "request-changes", "--name", "alpha", "--body", "Corrige le test", "--confirm", verdictRecordedHead)
	if err != nil {
		t.Fatal(err)
	}
	if want := englishText(t, clitext.SessionPRChangesRequested, clitext.Params{clitext.ParamNumber: forgefake.Number}); strings.TrimSpace(out) != want {
		t.Fatalf("request-changes output = %q, want %q", out, want)
	}
	requireOneReview(t, fake, contractsforge.ReviewVerdictRequestChanges, "Corrige le test")
}

func TestRequestChangesRefusesABlankTextBeforeAnyContact(t *testing.T) {
	fake := reviewFake(t)
	gate := &recordingGate{}
	opened := 0
	reg := newPRRegistryWithGate(t, verdictSession(t, verdictRecordedHead), gate, countingOpener(fake, &opened))
	_, err := runPR(t, reg, "request-changes", "--name", "alpha", "--body", "   ", "--confirm", verdictRecordedHead)
	if want := englishText(t, clitext.SessionPRReviewBodyRequired, clitext.Params{clitext.ParamNumber: forgefake.Number}); err == nil || err.Error() != want {
		t.Fatalf("request-changes with a blank text = %v, want %q", err, want)
	}
	if len(gate.calls) != 0 || opened != 0 || fake.reads != 0 || fake.attempts != 0 {
		t.Fatalf("request-changes with a blank text asked the gate %d times, opened the forge %d times, read it %d times and wrote %d times, want 0 0 0 0", len(gate.calls), opened, fake.reads, fake.attempts)
	}
}

func TestRequestChangesWithABlankTextOnASessionWithoutAPullRequestSaysThereIsNone(t *testing.T) {
	fake := reviewFake(t)
	gate := &recordingGate{}
	opened := 0
	reg := newPRRegistryWithGate(t, sessionforgetest.State(t, sessionforgetest.Clone(t), ""), gate, countingOpener(fake, &opened))
	_, err := runPR(t, reg, "request-changes", "--name", "alpha", "--body", "   ", "--confirm", verdictRecordedHead)
	if want := englishText(t, clitext.SessionPRNone, clitext.Params{clitext.ParamName: "alpha"}); err == nil || err.Error() != want {
		t.Fatalf("request-changes with a blank text and no pull request = %v, want %q", err, want)
	}
	if len(gate.calls) != 0 || opened != 0 {
		t.Fatalf("request-changes without a pull request asked the gate %d times and opened the forge %d times, want 0 and 0", len(gate.calls), opened)
	}
}

func TestApproveWithAMalformedConfirmTouchesNothing(t *testing.T) {
	fake := reviewFake(t)
	gate := &recordingGate{}
	opened := 0
	reg := newPRRegistryWithGate(t, verdictSession(t, verdictRecordedHead), gate, countingOpener(fake, &opened))
	_, err := runPR(t, reg, "approve", "--name", "alpha", "--confirm", "pas-un-sha")
	if want := englishText(t, clitext.SessionPRMergeUnconfirmed, clitext.Params{clitext.ParamName: "alpha"}); err == nil || err.Error() != want {
		t.Fatalf("approve with a malformed confirm = %v, want %q", err, want)
	}
	if len(gate.calls) != 0 || opened != 0 || fake.reads != 0 || fake.attempts != 0 {
		t.Fatalf("approve with a malformed confirm asked the gate %d times, opened the forge %d times, read it %d times and wrote %d times, want 0 0 0 0", len(gate.calls), opened, fake.reads, fake.attempts)
	}
}

func TestApproveCarriesTheConfirmedHeadWhenTheRecordedOneDiffers(t *testing.T) {
	fake := reviewFake(t)
	fake.Pull.HeadSHA = mustCommitSHA(t, verdictConfirmedHead)
	_, err := runPR(t, verdictRegistry(t, verdictSession(t, verdictRecordedHead), fake), "approve", "--name", "alpha", "--confirm", verdictConfirmedHead)
	if err != nil {
		t.Fatal(err)
	}
	requireOneReview(t, fake, contractsforge.ReviewVerdictApprove, "", verdictConfirmedHead)
}

func TestRequestChangesRefusesAMovedHeadBeforeAnyWrite(t *testing.T) {
	fake := reviewFake(t)
	fake.Pull.HeadSHA = mustCommitSHA(t, verdictMovedHead)
	_, err := runPR(t, verdictRegistry(t, verdictSession(t, verdictRecordedHead), fake), "request-changes", "--name", "alpha", "--body", "Corrige", "--confirm", verdictRecordedHead)
	want := englishText(t, clitext.SessionPRHeadChanged, clitext.Params{clitext.ParamNumber: forgefake.Number, clitext.ParamHead: verdictRecordedHead, clitext.ParamLive: verdictMovedHead})
	if err == nil || err.Error() != want {
		t.Fatalf("request-changes on a moved head = %v, want %q", err, want)
	}
	if fake.attempts != 0 || fake.reads != 1 {
		t.Fatalf("request-changes on a moved head read the forge %d times and wrote %d times, want 1 and 0", fake.reads, fake.attempts)
	}
}

func TestApproveDeclaresConfirmAsRequiredAndRefusesItsAbsenceAtParse(t *testing.T) {
	fake := reviewFake(t)
	gate := &recordingGate{}
	opened := 0
	reg := newPRRegistryWithGate(t, verdictSession(t, verdictRecordedHead), gate, countingOpener(fake, &opened))
	requireRequiredParam(t, reg, []string{"session", "pr", "approve"}, "confirm")
	requireRequiredParam(t, reg, []string{"session", "pr", "request-changes"}, "confirm")
	if _, err := runPR(t, reg, "approve", "--name", "alpha"); err == nil {
		t.Fatal("approve without --confirm was admitted")
	}
	if len(gate.calls) != 0 || opened != 0 || fake.reads != 0 || fake.attempts != 0 {
		t.Fatalf("approve without --confirm asked the gate %d times, opened the forge %d times, read it %d times and wrote %d times, want 0 0 0 0", len(gate.calls), opened, fake.reads, fake.attempts)
	}
}

func TestVerdictRefusesAMovedHeadWithoutRetrying(t *testing.T) {
	fake := reviewFake(t)
	fake.reviewErr = contractsforge.ErrHeadMoved
	_, err := runPR(t, verdictRegistry(t, verdictSession(t, verdictRecordedHead), fake), "approve", "--name", "alpha", "--confirm", verdictRecordedHead)
	if want := englishText(t, clitext.SessionPRHeadMoved, clitext.Params{clitext.ParamNumber: forgefake.Number, clitext.ParamHead: verdictRecordedHead}); err == nil || err.Error() != want {
		t.Fatalf("approve on a moved head = %v, want %q", err, want)
	}
	if fake.attempts != 1 {
		t.Fatalf("the forge was asked %d times, want exactly 1", fake.attempts)
	}
}

func TestVerdictNamesAForgeRefusalAsInvalid(t *testing.T) {
	fake := reviewFake(t)
	fake.reviewErr = contractsforge.ErrWriteRefused
	_, err := runPR(t, verdictRegistry(t, verdictSession(t, verdictRecordedHead), fake), "approve", "--name", "alpha", "--confirm", verdictRecordedHead)
	if want := englishText(t, clitext.SessionPRWriteRefused, clitext.Params{clitext.ParamNumber: forgefake.Number}); err == nil || err.Error() != want {
		t.Fatalf("approve refused as invalid = %v, want %q", err, want)
	}
}

func TestMergeCarriesTheConfirmedHeadWhenTheRecordedOneDiffers(t *testing.T) {
	fake := reviewFake(t)
	fake.Pull.HeadSHA = mustCommitSHA(t, verdictConfirmedHead)
	out, err := runPR(t, verdictRegistry(t, verdictSession(t, verdictRecordedHead), fake), "merge", "--name", "alpha", "--confirm", verdictConfirmedHead)
	if err != nil {
		t.Fatal(err)
	}
	if want := englishText(t, clitext.SessionPRMerged, clitext.Params{clitext.ParamNumber: forgefake.Number}); strings.TrimSpace(out) != want {
		t.Fatalf("merge output = %q, want %q", out, want)
	}
	if len(fake.merges) != 1 {
		t.Fatalf("merges = %d, want 1", len(fake.merges))
	}
	if got := fake.merges[0].Head().String(); got != verdictConfirmedHead {
		t.Fatalf("merge at %s, want the confirmed and live head %s, not the recorded %s", got, verdictConfirmedHead, verdictRecordedHead)
	}
}

func TestMergeMergesByMergeCommitAtTheConfirmedHead(t *testing.T) {
	fake := reviewFake(t)
	out, err := runPR(t, verdictRegistry(t, verdictSession(t, verdictRecordedHead), fake), "merge", "--name", "alpha", "--confirm", verdictRecordedHead)
	if err != nil {
		t.Fatal(err)
	}
	if want := englishText(t, clitext.SessionPRMerged, clitext.Params{clitext.ParamNumber: forgefake.Number}); strings.TrimSpace(out) != want {
		t.Fatalf("merge output = %q, want %q", out, want)
	}
	if len(fake.merges) != 1 {
		t.Fatalf("merges = %d, want 1", len(fake.merges))
	}
	merge := fake.merges[0]
	if merge.Method() != contractsforge.MergeMethodMerge || merge.Head().String() != verdictRecordedHead || merge.Ref().Number() != forgefake.Number {
		t.Fatalf("merge = method %v head %s number %d, want merge commit at %s on %d", merge.Method(), merge.Head(), merge.Ref().Number(), verdictRecordedHead, forgefake.Number)
	}
}

func TestMergeWithAMalformedConfirmTouchesNothing(t *testing.T) {
	fake := reviewFake(t)
	gate := &recordingGate{}
	opened := 0
	reg := newPRRegistryWithGate(t, verdictSession(t, verdictRecordedHead), gate, countingOpener(fake, &opened))
	_, err := runPR(t, reg, "merge", "--name", "alpha", "--confirm", "pas-un-sha")
	if want := englishText(t, clitext.SessionPRMergeUnconfirmed, clitext.Params{clitext.ParamName: "alpha"}); err == nil || err.Error() != want {
		t.Fatalf("merge with a malformed confirm = %v, want %q", err, want)
	}
	if len(gate.calls) != 0 || opened != 0 || fake.reads != 0 || fake.attempts != 0 {
		t.Fatalf("merge with a malformed confirm asked the gate %d times, opened the forge %d times, read it %d times and merged %d times, want 0 0 0 0", len(gate.calls), opened, fake.reads, fake.attempts)
	}
}

func TestMergeRefusesAMovedHeadAndSaysWhichHeadItIsNow(t *testing.T) {
	fake := reviewFake(t)
	_, err := runPR(t, verdictRegistry(t, verdictSession(t, verdictRecordedHead), fake), "merge", "--name", "alpha", "--confirm", verdictMovedHead)
	want := englishText(t, clitext.SessionPRHeadChanged, clitext.Params{clitext.ParamNumber: forgefake.Number, clitext.ParamHead: verdictMovedHead, clitext.ParamLive: verdictRecordedHead})
	if err == nil || err.Error() != want {
		t.Fatalf("merge on a moved head = %v, want %q", err, want)
	}
	if fake.attempts != 0 {
		t.Fatalf("the forge was asked to merge %d times, want 0", fake.attempts)
	}
}

func TestMergeDeclaresConfirmAsRequiredAndRefusesItsAbsenceAtParse(t *testing.T) {
	fake := reviewFake(t)
	gate := &recordingGate{}
	opened := 0
	reg := newPRRegistryWithGate(t, verdictSession(t, verdictRecordedHead), gate, countingOpener(fake, &opened))
	requireRequiredParam(t, reg, []string{"session", "pr", "merge"}, "confirm")
	_, err := runPR(t, reg, "merge", "--name", "alpha")
	if err == nil {
		t.Fatal("merge without --confirm was admitted")
	}
	if merged := englishText(t, clitext.SessionPRMergeUnconfirmed, clitext.Params{clitext.ParamName: "alpha"}); err.Error() == merged {
		t.Fatal("merge without --confirm reached the verb, which must refuse the missing parameter before it runs")
	}
	if len(gate.calls) != 0 || opened != 0 || fake.reads != 0 || fake.attempts != 0 {
		t.Fatalf("merge without --confirm asked the gate %d times, opened the forge %d times, read it %d times and merged %d times, want 0 0 0 0", len(gate.calls), opened, fake.reads, fake.attempts)
	}
}

func requireRequiredParam(t *testing.T, reg *cli.Registry, path []string, name string) {
	t.Helper()
	facts, ok := reg.Index().Mounted(path)
	if !ok {
		t.Fatalf("%v is not mounted", path)
	}
	for _, param := range facts.Params {
		if param.Name != name {
			continue
		}
		if !param.Required {
			t.Fatalf("%v declares %s as optional, want required", path, name)
		}
		return
	}
	t.Fatalf("%v declares no parameter %s", path, name)
}

func TestMergeWithoutAConfirmedHeadSendsNothing(t *testing.T) {
	fake := reviewFake(t)
	st := verdictSession(t, verdictRecordedHead)
	_, err := sessionforge.NewDesk(sessionforgetest.Needs(st, fake)).Merge(t.Context(), "alpha", "")
	if !errors.Is(err, sessionforge.ErrMergeUnconfirmed) {
		t.Fatalf("merge without confirm = %v, want ErrMergeUnconfirmed", err)
	}
	if fake.attempts != 0 {
		t.Fatalf("the forge was asked to merge %d times, want 0", fake.attempts)
	}
}

func TestMergeReportsTheStateTheForgeRefusedItIn(t *testing.T) {
	fake := reviewFake(t)
	fake.mergeErr = &contractsforge.MergeRefusedError{State: contractsforge.MergeStateBlocked}
	_, err := runPR(t, verdictRegistry(t, verdictSession(t, verdictRecordedHead), fake), "merge", "--name", "alpha", "--confirm", verdictRecordedHead)
	want := englishText(t, clitext.SessionPRMergeRefused, clitext.Params{
		clitext.ParamNumber: forgefake.Number,
		clitext.ParamMerge:  englishText(t, clitext.SessionPRMergeBlocked, nil),
	})
	if err == nil || err.Error() != want {
		t.Fatalf("merge refused by the forge = %v, want %q", err, want)
	}
}

func TestVerdictVerbsRefuseAForgeThatCannotReview(t *testing.T) {
	st := verdictSession(t, verdictRecordedHead)
	client := &forgefake.Fake{Pull: forgefake.OpenPull(t)}
	reg := verdictRegistry(t, st, client)
	want := englishText(t, clitext.SessionPRReviewUnsupported, clitext.Params{clitext.ParamForge: forgeport.Name()})
	for _, args := range [][]string{
		{"approve", "--confirm", verdictRecordedHead},
		{"request-changes", "--body", "Corrige", "--confirm", verdictRecordedHead},
		{"merge", "--confirm", verdictRecordedHead},
	} {
		_, err := runPR(t, reg, append(args, "--name", "alpha")...)
		if err == nil || err.Error() != want {
			t.Fatalf("%v on a forge without review = %v, want %q", args, err, want)
		}
	}
}

func TestVerdictVerbsRefuseARedirectedOriginBeforeAskingIt(t *testing.T) {
	verbs := []struct {
		name string
		args []string
	}{
		{"approve", []string{"approve", "--confirm", verdictRecordedHead}},
		{"request-changes", []string{"request-changes", "--body", "Corrige", "--confirm", verdictRecordedHead}},
		{"merge", []string{"merge", "--confirm", verdictRecordedHead}},
	}
	for _, verb := range verbs {
		for _, tc := range redirectCases() {
			t.Run(verb.name+"/"+tc.name, func(t *testing.T) {
				requireVerdictRefusedOnRedirect(t, tc, verb.name, verb.args)
			})
		}
	}
}

func requireVerdictRefusedOnRedirect(t *testing.T, tc redirectCase, name string, args []string) {
	t.Helper()
	dir, bare, decoy := redirectFixture(t)
	tc.setup(t, dir, bare, decoy)
	trace := traceGit(t)
	st := endState(t, filepath.Join(t.TempDir(), "state.json"), dir)
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestOpen, HeadSHA: verdictRecordedHead}); err != nil {
		t.Fatal(err)
	}
	gate := &recordingGate{}
	opened := 0
	_, err := runPR(t, redirectRegistry(t, st, gate, &opened), append(args, "--name", "alpha")...)
	if want := englishText(t, clitext.SessionPRRedirected, nil); err == nil || err.Error() != want {
		t.Fatalf("%s through a redirected origin = %v, want %q", name, err, want)
	}
	if len(gate.calls) != 0 || opened != 0 {
		t.Fatalf("%s through a redirected origin asked the gate %d times and opened the forge %d times, want 0 and 0", name, len(gate.calls), opened)
	}
	requireNoContact(t, trace)
}

func TestVerdictVerbsAskTheGateForTheEffectOfTheirWeight(t *testing.T) {
	cases := []struct {
		name   string
		args   []string
		effect contracts.Effect
	}{
		{"approve", []string{"approve", "--confirm", verdictRecordedHead}, contracts.EffectSend},
		{"request-changes", []string{"request-changes", "--body", "Corrige", "--confirm", verdictRecordedHead}, contracts.EffectSend},
		{"merge", []string{"merge", "--confirm", verdictRecordedHead}, contracts.EffectAdmin},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := verdictSession(t, verdictRecordedHead)
			gate := &recordingGate{}
			reg := newPRRegistryWithGate(t, st, gate, sessionforgetest.Opener(reviewFake(t)))
			if _, err := runPR(t, reg, append(tc.args, "--name", "alpha")...); err != nil {
				t.Fatalf("%s through the gate = %v, want an admitted write", tc.name, err)
			}
			requireSingleGateCall(t, gate.calls, tc.effect)
		})
	}
}

func TestMergeTakesThePullRequestOutOfTheInboxAtOnce(t *testing.T) {
	fake := reviewFake(t)
	st := sessionforgetest.State(t, sessionforgetest.Clone(t), "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestOpen, HeadSHA: verdictRecordedHead, Merge: contractsforge.MergeStateClean, Checks: contracts.ChecksPassed}); err != nil {
		t.Fatal(err)
	}
	reg := verdictRegistry(t, st, fake)
	if got := inboxSessions(t, reg); !slices.Contains(got, "alpha") {
		t.Fatalf("inbox before the merge = %v, want alpha awaiting the user", got)
	}
	if _, err := runPR(t, reg, "merge", "--name", "alpha", "--confirm", verdictRecordedHead); err != nil {
		t.Fatal(err)
	}
	if got := inboxSessions(t, reg); slices.Contains(got, "alpha") {
		t.Fatalf("inbox right after the merge = %v, want alpha gone without waiting for the watcher", got)
	}
}

func TestMergeReportsSuccessWhenTheRecordCannotBeSaved(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	st, err := state.LoadState(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "alpha", ChannelID: "chan-alpha", Dir: sessionforgetest.Clone(t)}, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestOpen, HeadSHA: verdictRecordedHead, Merge: contractsforge.MergeStateClean, Checks: contracts.ChecksPassed}); err != nil {
		t.Fatal(err)
	}
	fake := reviewFake(t)
	fake.afterMerge = func() {
		if err := os.Remove(statePath); err != nil {
			t.Errorf("remove state: %v", err)
		}
		if err := os.Mkdir(statePath, 0o700); err != nil {
			t.Errorf("block state: %v", err)
		}
	}
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	reg := verdictRegistry(t, st, fake)
	if _, err := runPR(t, reg, "merge", "--name", "alpha", "--confirm", verdictRecordedHead); err != nil {
		t.Fatalf("merge whose record cannot be saved = %v, want success: the pull request is merged on the forge", err)
	}
	if len(fake.merges) != 1 {
		t.Fatalf("merges = %d, want 1", len(fake.merges))
	}
	if !strings.Contains(logs.String(), "merged pull request not recorded") {
		t.Fatalf("log = %q, want the unrecorded merge logged", logs.String())
	}
}

func inboxSessions(t *testing.T, reg *cli.Registry) []string {
	t.Helper()
	out, err := runPR(t, reg, "inbox", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []inboxJSON
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("inbox %q does not decode: %v", out, err)
	}
	var sessions []string
	for i := range rows {
		sessions = append(sessions, rows[i].Session)
	}
	return sessions
}
