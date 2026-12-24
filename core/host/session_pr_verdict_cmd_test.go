package host

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/forgeport"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	verdictRecordedHead  = "1111111111111111111111111111111111111111"
	verdictMovedHead     = "2222222222222222222222222222222222222222"
	verdictConfirmedHead = "3333333333333333333333333333333333333333"
)

type fakeReviewForge struct {
	forgefake.Fake

	reviews    []contracts.ReviewSubmission
	merges     []contracts.PullRequestMerge
	marked     []contracts.PullRequestRef
	resolved   []contracts.ThreadRef
	commented  []contracts.LineComment
	attempts   int
	reads      int
	reviewErr  error
	mergeErr   error
	writeErr   error
	afterMerge func()
}

var _ contracts.ForgeReviewer = (*fakeReviewForge)(nil)

func (f *fakeReviewForge) PullRequest(ctx context.Context, ref contracts.PullRequestRef, revision contracts.Revision) (contracts.PullRequest, error) {
	f.reads++
	return f.Fake.PullRequest(ctx, ref, revision)
}

func (f *fakeReviewForge) MarkReadyForReview(_ context.Context, ref contracts.PullRequestRef) error {
	f.attempts++
	if f.writeErr != nil {
		return f.writeErr
	}
	f.marked = append(f.marked, ref)
	return nil
}

func (f *fakeReviewForge) CommentOnLine(_ context.Context, comment contracts.LineComment) error {
	f.attempts++
	if f.writeErr != nil {
		return f.writeErr
	}
	f.commented = append(f.commented, comment)
	return nil
}

func (f *fakeReviewForge) ResolveThread(_ context.Context, thread contracts.ThreadRef) error {
	f.attempts++
	if f.writeErr != nil {
		return f.writeErr
	}
	f.resolved = append(f.resolved, thread)
	return nil
}

func (f *fakeReviewForge) SubmitReview(_ context.Context, review contracts.ReviewSubmission) error {
	f.attempts++
	if f.reviewErr != nil {
		return f.reviewErr
	}
	f.reviews = append(f.reviews, review)
	return nil
}

func (f *fakeReviewForge) MergeAtHead(_ context.Context, merge contracts.PullRequestMerge) error {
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

func mustCommitSHA(t *testing.T, text string) contracts.CommitSHA {
	t.Helper()
	sha, err := contracts.ParseCommitSHA(text)
	if err != nil {
		t.Fatal(err)
	}
	return sha
}

func verdictSession(t *testing.T, head string) *state.State {
	t.Helper()
	st := prState(t, prFixtureRepo(t), "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestOpen, HeadSHA: head}); err != nil {
		t.Fatal(err)
	}
	return st
}

func verdictPRs(t *testing.T, st *state.State, gate repositoryGate, client contracts.Forge) sessionPRs {
	t.Helper()
	return newSessionPRs(clitext.NewMessages(), fixedLanguage(i18n.English), st, gate, prForgeOpener(client), sessionPRForgeLimit, &sessionNotices{}, nil)
}

func verdictRegistry(t *testing.T, st *state.State, client contracts.Forge) *cli.Registry {
	t.Helper()
	return newPRRegistryWithGate(t, st, coveringGate(t, prFixtureRepository), prForgeOpener(client))
}

func requireOneReview(t *testing.T, fake *fakeReviewForge, verdict contracts.ReviewVerdict, body string) {
	t.Helper()
	if len(fake.reviews) != 1 {
		t.Fatalf("reviews submitted = %d, want 1", len(fake.reviews))
	}
	review := fake.reviews[0]
	if review.Verdict() != verdict || review.Body() != body || review.Head().String() != verdictRecordedHead || review.Ref().Number() != forgefake.Number {
		t.Fatalf("review = verdict %v body %q head %s number %d, want verdict %v body %q head %s number %d", review.Verdict(), review.Body(), review.Head(), review.Ref().Number(), verdict, body, verdictRecordedHead, forgefake.Number)
	}
}

func verdictInput(name string, extra map[string]string) contracts.Input {
	args := map[string]string{paramName: name}
	for key, value := range extra {
		args[key] = value
	}
	return contracts.Input{Args: args}
}

func TestApproveSubmitsAnApprovalOnTheRecordedHead(t *testing.T) {
	fake := reviewFake(t)
	out, err := runPR(t, verdictRegistry(t, verdictSession(t, verdictRecordedHead), fake), verbPRApprove, "--name", "alpha")
	if err != nil {
		t.Fatal(err)
	}
	if want := endText(t, clitext.SessionPRApproved, clitext.Params{clitext.ParamNumber: forgefake.Number}); strings.TrimSpace(out) != want {
		t.Fatalf("approve output = %q, want %q", out, want)
	}
	requireOneReview(t, fake, contracts.ReviewVerdictApprove, "")
}

func TestRequestChangesSubmitsTheReviewWithItsText(t *testing.T) {
	fake := reviewFake(t)
	out, err := runPR(t, verdictRegistry(t, verdictSession(t, verdictRecordedHead), fake), verbPRRequestChanges, "--name", "alpha", "--body", "Corrige le test")
	if err != nil {
		t.Fatal(err)
	}
	if want := endText(t, clitext.SessionPRChangesRequested, clitext.Params{clitext.ParamNumber: forgefake.Number}); strings.TrimSpace(out) != want {
		t.Fatalf("request-changes output = %q, want %q", out, want)
	}
	requireOneReview(t, fake, contracts.ReviewVerdictRequestChanges, "Corrige le test")
}

func TestRequestChangesRefusesABlankTextBeforeAnyContact(t *testing.T) {
	fake := reviewFake(t)
	gate := &recordingGate{inner: coveringGate(t, prFixtureRepository)}
	opened := 0
	reg := newPRRegistryWithGate(t, verdictSession(t, verdictRecordedHead), gate, countingOpener(fake, &opened))
	_, err := runPR(t, reg, verbPRRequestChanges, "--name", "alpha", "--body", "   ")
	if want := endText(t, clitext.SessionPRReviewBodyRequired, clitext.Params{clitext.ParamNumber: forgefake.Number}); err == nil || err.Error() != want {
		t.Fatalf("request-changes with a blank text = %v, want %q", err, want)
	}
	if len(gate.calls) != 0 || opened != 0 || fake.reads != 0 || fake.attempts != 0 {
		t.Fatalf("request-changes with a blank text asked the gate %d times, opened the forge %d times, read it %d times and wrote %d times, want 0 0 0 0", len(gate.calls), opened, fake.reads, fake.attempts)
	}
}

func TestRequestChangesWithABlankTextOnASessionWithoutAPullRequestSaysThereIsNone(t *testing.T) {
	fake := reviewFake(t)
	gate := &recordingGate{inner: coveringGate(t, prFixtureRepository)}
	opened := 0
	reg := newPRRegistryWithGate(t, prState(t, prFixtureRepo(t), ""), gate, countingOpener(fake, &opened))
	_, err := runPR(t, reg, verbPRRequestChanges, "--name", "alpha", "--body", "   ")
	if want := endText(t, clitext.SessionPRNone, clitext.Params{clitext.ParamName: "alpha"}); err == nil || err.Error() != want {
		t.Fatalf("request-changes with a blank text and no pull request = %v, want %q", err, want)
	}
	if len(gate.calls) != 0 || opened != 0 {
		t.Fatalf("request-changes without a pull request asked the gate %d times and opened the forge %d times, want 0 and 0", len(gate.calls), opened)
	}
}

func TestApproveRefusesARecordedHeadThatIsNoSHA(t *testing.T) {
	fake := reviewFake(t)
	_, err := runPR(t, verdictRegistry(t, verdictSession(t, ""), fake), verbPRApprove, "--name", "alpha")
	if want := endText(t, clitext.SessionPRHeadUnrecorded, clitext.Params{clitext.ParamNumber: forgefake.Number}); err == nil || err.Error() != want {
		t.Fatalf("approve on an unrecorded head = %v, want %q", err, want)
	}
	if fake.attempts != 0 {
		t.Fatalf("the forge was asked %d times, want 0", fake.attempts)
	}
}

func TestVerdictRefusesAMovedHeadWithoutRetrying(t *testing.T) {
	fake := reviewFake(t)
	fake.reviewErr = contracts.ErrHeadMoved
	_, err := runPR(t, verdictRegistry(t, verdictSession(t, verdictRecordedHead), fake), verbPRApprove, "--name", "alpha")
	if want := endText(t, clitext.SessionPRHeadMoved, clitext.Params{clitext.ParamNumber: forgefake.Number, clitext.ParamHead: verdictRecordedHead}); err == nil || err.Error() != want {
		t.Fatalf("approve on a moved head = %v, want %q", err, want)
	}
	if fake.attempts != 1 {
		t.Fatalf("the forge was asked %d times, want exactly 1", fake.attempts)
	}
}

func TestVerdictNamesAForgeRefusalAsInvalid(t *testing.T) {
	fake := reviewFake(t)
	fake.reviewErr = contracts.ErrForgeWriteRefused
	_, err := runPR(t, verdictRegistry(t, verdictSession(t, verdictRecordedHead), fake), verbPRApprove, "--name", "alpha")
	if want := endText(t, clitext.SessionPRWriteRefused, clitext.Params{clitext.ParamNumber: forgefake.Number}); err == nil || err.Error() != want {
		t.Fatalf("approve refused as invalid = %v, want %q", err, want)
	}
}

func TestMergeCarriesTheConfirmedHeadWhenTheRecordedOneDiffers(t *testing.T) {
	fake := reviewFake(t)
	fake.Pull.HeadSHA = mustCommitSHA(t, verdictConfirmedHead)
	out, err := runPR(t, verdictRegistry(t, verdictSession(t, verdictRecordedHead), fake), verbPRMerge, "--name", "alpha", "--confirm", verdictConfirmedHead)
	if err != nil {
		t.Fatal(err)
	}
	if want := endText(t, clitext.SessionPRMerged, clitext.Params{clitext.ParamNumber: forgefake.Number}); strings.TrimSpace(out) != want {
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
	out, err := runPR(t, verdictRegistry(t, verdictSession(t, verdictRecordedHead), fake), verbPRMerge, "--name", "alpha", "--confirm", verdictRecordedHead)
	if err != nil {
		t.Fatal(err)
	}
	if want := endText(t, clitext.SessionPRMerged, clitext.Params{clitext.ParamNumber: forgefake.Number}); strings.TrimSpace(out) != want {
		t.Fatalf("merge output = %q, want %q", out, want)
	}
	if len(fake.merges) != 1 {
		t.Fatalf("merges = %d, want 1", len(fake.merges))
	}
	merge := fake.merges[0]
	if merge.Method() != contracts.MergeMethodMerge || merge.Head().String() != verdictRecordedHead || merge.Ref().Number() != forgefake.Number {
		t.Fatalf("merge = method %v head %s number %d, want merge commit at %s on %d", merge.Method(), merge.Head(), merge.Ref().Number(), verdictRecordedHead, forgefake.Number)
	}
}

func TestMergeWithAMalformedConfirmTouchesNothing(t *testing.T) {
	fake := reviewFake(t)
	gate := &recordingGate{inner: coveringGate(t, prFixtureRepository)}
	opened := 0
	reg := newPRRegistryWithGate(t, verdictSession(t, verdictRecordedHead), gate, countingOpener(fake, &opened))
	_, err := runPR(t, reg, verbPRMerge, "--name", "alpha", "--confirm", "pas-un-sha")
	if want := endText(t, clitext.SessionPRMergeUnconfirmed, clitext.Params{clitext.ParamName: "alpha"}); err == nil || err.Error() != want {
		t.Fatalf("merge with a malformed confirm = %v, want %q", err, want)
	}
	if len(gate.calls) != 0 || opened != 0 || fake.reads != 0 || fake.attempts != 0 {
		t.Fatalf("merge with a malformed confirm asked the gate %d times, opened the forge %d times, read it %d times and merged %d times, want 0 0 0 0", len(gate.calls), opened, fake.reads, fake.attempts)
	}
}

func TestMergeRefusesAMovedHeadAndSaysWhichHeadItIsNow(t *testing.T) {
	fake := reviewFake(t)
	_, err := runPR(t, verdictRegistry(t, verdictSession(t, verdictRecordedHead), fake), verbPRMerge, "--name", "alpha", "--confirm", verdictMovedHead)
	want := endText(t, clitext.SessionPRHeadChanged, clitext.Params{clitext.ParamNumber: forgefake.Number, clitext.ParamHead: verdictMovedHead, clitext.ParamLive: verdictRecordedHead})
	if err == nil || err.Error() != want {
		t.Fatalf("merge on a moved head = %v, want %q", err, want)
	}
	if fake.attempts != 0 {
		t.Fatalf("the forge was asked to merge %d times, want 0", fake.attempts)
	}
}

func TestMergeDeclaresConfirmAsRequiredAndRefusesItsAbsenceAtParse(t *testing.T) {
	fake := reviewFake(t)
	gate := &recordingGate{inner: coveringGate(t, prFixtureRepository)}
	opened := 0
	reg := newPRRegistryWithGate(t, verdictSession(t, verdictRecordedHead), gate, countingOpener(fake, &opened))
	requireRequiredParam(t, reg, []string{nsSession, verbPR, verbPRMerge}, paramConfirm)
	_, err := runPR(t, reg, verbPRMerge, "--name", "alpha")
	if err == nil {
		t.Fatal("merge without --confirm was admitted")
	}
	if merged := endText(t, clitext.SessionPRMergeUnconfirmed, clitext.Params{clitext.ParamName: "alpha"}); err.Error() == merged {
		t.Fatal("merge without --confirm reached the verb, which must refuse the missing parameter before it runs")
	}
	if len(gate.calls) != 0 || opened != 0 || fake.reads != 0 || fake.attempts != 0 {
		t.Fatalf("merge without --confirm asked the gate %d times, opened the forge %d times, read it %d times and merged %d times, want 0 0 0 0", len(gate.calls), opened, fake.reads, fake.attempts)
	}
}

func requireRequiredParam(t *testing.T, reg *cli.Registry, path []string, name string) {
	t.Helper()
	for _, param := range mountedLeaf(t, reg, path).Params {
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
	_, err := verdictPRs(t, st, coveringGate(t, prFixtureRepository), fake).merge(WithLocalOperator(t.Context()), verdictInput("alpha", nil))
	if want := endText(t, clitext.SessionPRMergeUnconfirmed, clitext.Params{clitext.ParamName: "alpha"}); err == nil || err.Error() != want {
		t.Fatalf("merge without confirm = %v, want %q", err, want)
	}
	if fake.attempts != 0 {
		t.Fatalf("the forge was asked to merge %d times, want 0", fake.attempts)
	}
}

func TestMergeReportsTheStateTheForgeRefusedItIn(t *testing.T) {
	fake := reviewFake(t)
	fake.mergeErr = &contracts.ForgeMergeRefusedError{State: contracts.MergeStateBlocked}
	_, err := runPR(t, verdictRegistry(t, verdictSession(t, verdictRecordedHead), fake), verbPRMerge, "--name", "alpha", "--confirm", verdictRecordedHead)
	want := endText(t, clitext.SessionPRMergeRefused, clitext.Params{
		clitext.ParamNumber: forgefake.Number,
		clitext.ParamMerge:  endText(t, clitext.SessionPRMergeBlocked, nil),
	})
	if err == nil || err.Error() != want {
		t.Fatalf("merge refused by the forge = %v, want %q", err, want)
	}
}

func TestVerdictVerbsRefuseAForgeThatCannotReview(t *testing.T) {
	st := verdictSession(t, verdictRecordedHead)
	client := &forgefake.Fake{Pull: forgefake.OpenPull(t)}
	reg := verdictRegistry(t, st, client)
	want := endText(t, clitext.SessionPRReviewUnsupported, clitext.Params{clitext.ParamForge: forgeport.Name()})
	for _, args := range [][]string{
		{verbPRApprove},
		{verbPRRequestChanges, "--body", "Corrige"},
		{verbPRMerge, "--confirm", verdictRecordedHead},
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
		{verbPRApprove, []string{verbPRApprove}},
		{verbPRRequestChanges, []string{verbPRRequestChanges, "--body", "Corrige"}},
		{verbPRMerge, []string{verbPRMerge, "--confirm", verdictRecordedHead}},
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
	gate := &recordingGate{inner: coveringGate(t, prFixtureRepository)}
	opened := 0
	_, err := runPR(t, redirectRegistry(t, st, gate, &opened), append(args, "--name", "alpha")...)
	if want := endText(t, clitext.SessionPRRedirected, nil); err == nil || err.Error() != want {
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
		{verbPRApprove, []string{verbPRApprove}, contracts.EffectSend},
		{verbPRRequestChanges, []string{verbPRRequestChanges, "--body", "Corrige"}, contracts.EffectSend},
		{verbPRMerge, []string{verbPRMerge, "--confirm", verdictRecordedHead}, contracts.EffectAdmin},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := verdictSession(t, verdictRecordedHead)
			gate := &recordingGate{inner: coveringGate(t, prFixtureRepository)}
			reg := newPRRegistryWithGate(t, st, gate, prForgeOpener(reviewFake(t)))
			if _, err := runPR(t, reg, append(tc.args, "--name", "alpha")...); err != nil {
				t.Fatalf("%s through the gate = %v, want an admitted write", tc.name, err)
			}
			requireSingleGateCall(t, gate.calls, tc.effect)
		})
	}
}

func TestVerdictVerbsDeclareTheirLevelAndNoAgentReachesThem(t *testing.T) {
	reg := operatorRegistryForTest(t)
	requireDeclaredLevel(t, reg, []string{nsSession, verbPR, verbPRApprove}, contracts.LevelSend)
	requireDeclaredLevel(t, reg, []string{nsSession, verbPR, verbPRRequestChanges}, contracts.LevelSend)
	requireDeclaredLevel(t, reg, []string{nsSession, verbPR, verbPRMerge}, contracts.LevelAdmin)
	approve := []string{nsSession, verbPR, verbPRApprove, "--name", "alpha"}
	merge := []string{nsSession, verbPR, verbPRMerge, "--name", "alpha", "--confirm", verdictRecordedHead}
	requireDecision(t, reg, merge, authz.Human(authz.RoleOwner), true)
	requireDecision(t, reg, merge, authz.Human(authz.RoleMember), false)
	requireDecision(t, reg, merge, authz.Agent(), false)
	requireDecision(t, reg, approve, authz.Agent(), false)
}

func TestMergeTakesThePullRequestOutOfTheInboxAtOnce(t *testing.T) {
	fake := reviewFake(t)
	st := prState(t, prFixtureRepo(t), "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestOpen, HeadSHA: verdictRecordedHead, Merge: contracts.MergeStateClean, Checks: contracts.ChecksPassed}); err != nil {
		t.Fatal(err)
	}
	reg := verdictRegistry(t, st, fake)
	if got := inboxSessions(t, reg); !slices.Contains(got, "alpha") {
		t.Fatalf("inbox before the merge = %v, want alpha awaiting the user", got)
	}
	if _, err := runPR(t, reg, verbPRMerge, "--name", "alpha", "--confirm", verdictRecordedHead); err != nil {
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
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "alpha", ChannelID: "chan-alpha", Dir: prFixtureRepo(t)}, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestOpen, HeadSHA: verdictRecordedHead, Merge: contracts.MergeStateClean, Checks: contracts.ChecksPassed}); err != nil {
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
	if _, err := runPR(t, reg, verbPRMerge, "--name", "alpha", "--confirm", verdictRecordedHead); err != nil {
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
	out, err := runPR(t, reg, verbPRInbox, "--json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []prInboxView
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("inbox %q does not decode: %v", out, err)
	}
	var sessions []string
	for i := range rows {
		sessions = append(sessions, rows[i].Session)
	}
	return sessions
}
