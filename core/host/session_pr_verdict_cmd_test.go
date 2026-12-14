package host

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/forgeport"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	verdictRecordedHead = "1111111111111111111111111111111111111111"
	verdictMovedHead    = "2222222222222222222222222222222222222222"
)

type fakeReviewForge struct {
	fakePRForge
	reviews   []contracts.ReviewSubmission
	merges    []contracts.PullRequestMerge
	attempts  int
	reviewErr error
	mergeErr  error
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
	return nil
}

func reviewFake(t *testing.T) *fakeReviewForge {
	t.Helper()
	pull := prNumbered(t)
	pull.HeadSHA = mustCommitSHA(t, verdictRecordedHead)
	return &fakeReviewForge{fakePRForge: fakePRForge{pullRequest: pull}}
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
	if err := st.RecordPullRequest("alpha", state.PullRequestRecord{Number: prTestNumber, State: contracts.PullRequestOpen, HeadSHA: head}); err != nil {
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
	if review.Verdict() != verdict || review.Body() != body || review.Head().String() != verdictRecordedHead || review.Ref().Number() != prTestNumber {
		t.Fatalf("review = verdict %v body %q head %s number %d, want verdict %v body %q head %s number %d", review.Verdict(), review.Body(), review.Head(), review.Ref().Number(), verdict, body, verdictRecordedHead, prTestNumber)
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
	if want := endText(t, clitext.SessionPRApproved, clitext.Params{clitext.ParamNumber: prTestNumber}); strings.TrimSpace(out) != want {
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
	if want := endText(t, clitext.SessionPRChangesRequested, clitext.Params{clitext.ParamNumber: prTestNumber}); strings.TrimSpace(out) != want {
		t.Fatalf("request-changes output = %q, want %q", out, want)
	}
	requireOneReview(t, fake, contracts.ReviewVerdictRequestChanges, "Corrige le test")
}

func TestRequestChangesRefusesABlankTextBeforeSending(t *testing.T) {
	fake := reviewFake(t)
	_, err := runPR(t, verdictRegistry(t, verdictSession(t, verdictRecordedHead), fake), verbPRRequestChanges, "--name", "alpha", "--body", "   ")
	if want := endText(t, clitext.SessionPRReviewBodyRequired, clitext.Params{clitext.ParamNumber: prTestNumber}); err == nil || err.Error() != want {
		t.Fatalf("request-changes with a blank text = %v, want %q", err, want)
	}
	if fake.attempts != 0 {
		t.Fatalf("the forge was asked %d times, want 0", fake.attempts)
	}
}

func TestApproveRefusesARecordedHeadThatIsNoSHA(t *testing.T) {
	fake := reviewFake(t)
	_, err := runPR(t, verdictRegistry(t, verdictSession(t, ""), fake), verbPRApprove, "--name", "alpha")
	if want := endText(t, clitext.SessionPRHeadUnrecorded, clitext.Params{clitext.ParamNumber: prTestNumber}); err == nil || err.Error() != want {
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
	if want := endText(t, clitext.SessionPRHeadMoved, clitext.Params{clitext.ParamNumber: prTestNumber, clitext.ParamHead: verdictRecordedHead}); err == nil || err.Error() != want {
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
	if want := endText(t, clitext.SessionPRWriteRefused, clitext.Params{clitext.ParamNumber: prTestNumber}); err == nil || err.Error() != want {
		t.Fatalf("approve refused as invalid = %v, want %q", err, want)
	}
}

func TestMergeMergesByMergeCommitAtTheConfirmedHead(t *testing.T) {
	fake := reviewFake(t)
	out, err := runPR(t, verdictRegistry(t, verdictSession(t, verdictRecordedHead), fake), verbPRMerge, "--name", "alpha", "--confirm", verdictRecordedHead)
	if err != nil {
		t.Fatal(err)
	}
	if want := endText(t, clitext.SessionPRMerged, clitext.Params{clitext.ParamNumber: prTestNumber}); strings.TrimSpace(out) != want {
		t.Fatalf("merge output = %q, want %q", out, want)
	}
	if len(fake.merges) != 1 {
		t.Fatalf("merges = %d, want 1", len(fake.merges))
	}
	merge := fake.merges[0]
	if merge.Method() != contracts.MergeMethodMerge || merge.Head().String() != verdictRecordedHead || merge.Ref().Number() != prTestNumber {
		t.Fatalf("merge = method %v head %s number %d, want merge commit at %s on %d", merge.Method(), merge.Head(), merge.Ref().Number(), verdictRecordedHead, prTestNumber)
	}
}

func TestMergeSendsNothingWithoutAHeadTheDaemonVerifies(t *testing.T) {
	cases := []struct {
		name    string
		confirm string
		want    string
	}{
		{"malformed", "pas-un-sha", endText(t, clitext.SessionPRMergeUnconfirmed, clitext.Params{clitext.ParamName: "alpha"})},
		{"moved", verdictMovedHead, endText(t, clitext.SessionPRHeadMoved, clitext.Params{clitext.ParamNumber: prTestNumber, clitext.ParamHead: verdictMovedHead})},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := reviewFake(t)
			_, err := runPR(t, verdictRegistry(t, verdictSession(t, verdictRecordedHead), fake), verbPRMerge, "--name", "alpha", "--confirm", tc.confirm)
			if err == nil || err.Error() != tc.want {
				t.Fatalf("merge with confirm %q = %v, want %q", tc.confirm, err, tc.want)
			}
			if fake.attempts != 0 {
				t.Fatalf("the forge was asked to merge %d times, want 0", fake.attempts)
			}
		})
	}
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
		clitext.ParamNumber: prTestNumber,
		clitext.ParamMerge:  endText(t, clitext.SessionPRMergeBlocked, nil),
	})
	if err == nil || err.Error() != want {
		t.Fatalf("merge refused by the forge = %v, want %q", err, want)
	}
}

func TestVerdictVerbsRefuseAForgeThatCannotReview(t *testing.T) {
	st := verdictSession(t, verdictRecordedHead)
	client := &fakePRForge{pullRequest: prNumbered(t)}
	want := endText(t, clitext.SessionPRReviewUnsupported, clitext.Params{clitext.ParamForge: forgeport.Name()})
	for _, args := range [][]string{
		{verbPRApprove},
		{verbPRRequestChanges, "--body", "Corrige"},
		{verbPRMerge, "--confirm", verdictRecordedHead},
	} {
		_, err := runPR(t, verdictRegistry(t, st, client), append(args, "--name", "alpha")...)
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
				dir, bare, decoy := redirectFixture(t)
				tc.setup(t, dir, bare, decoy)
				trace := traceGit(t)
				st := endState(t, filepath.Join(t.TempDir(), "state.json"), dir)
				if err := st.RecordPullRequest("alpha", state.PullRequestRecord{Number: prTestNumber, State: contracts.PullRequestOpen, HeadSHA: verdictRecordedHead}); err != nil {
					t.Fatal(err)
				}
				gate := &recordingGate{inner: coveringGate(t, prFixtureRepository)}
				opened := 0
				_, err := runPR(t, redirectRegistry(t, st, gate, &opened), append(verb.args, "--name", "alpha")...)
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

func TestVerdictVerbsAskTheGateForAWriteEffect(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{verbPRApprove, []string{verbPRApprove}},
		{verbPRRequestChanges, []string{verbPRRequestChanges, "--body", "Corrige"}},
		{verbPRMerge, []string{verbPRMerge, "--confirm", verdictRecordedHead}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := verdictSession(t, verdictRecordedHead)
			gate := &recordingGate{inner: coveringGate(t, prFixtureRepository)}
			reg := newPRRegistryWithGate(t, st, gate, prForgeOpener(reviewFake(t)))
			if _, err := runPR(t, reg, append(tc.args, "--name", "alpha")...); err != nil {
				t.Logf("%s after the gate: %v", tc.name, err)
			}
			requireSingleGateCall(t, gate.calls, prFixtureRepository, contracts.EffectWrite)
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
	requireDecision(t, reg, merge, authz.RoleOwner, true)
	requireDecision(t, reg, merge, authz.RoleMember, false)
	requireDecision(t, reg, merge, authz.RoleAgent, false)
	requireDecision(t, reg, approve, authz.RoleAgent, false)
}
