package approvecmd_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalview"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvecmd"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func TestAnAnswerReachesTheQuestionThatWaits(t *testing.T) {
	rig := newRig(t, i18n.English)
	rig.questions.pending = []approvecmd.Pending{{ID: "q1"}, {ID: "q2"}, {ID: "q3"}}
	rig.must(t, i18n.English, "allow", "q1")
	rig.must(t, i18n.English, "allow", "q2", "--always")
	rig.must(t, i18n.English, "deny", "q3")
	for id, want := range map[string]approvaldesk.Scope{"q1": approvaldesk.Once, "q2": approvaldesk.Always, "q3": approvaldesk.Refused} {
		if got := rig.questions.answered[id]; got != want {
			t.Errorf("%s answered with %v, want %v", id, got, want)
		}
	}
	if _, err := rig.run(t.Context(), i18n.English, "allow", "q1", "--session"); !errors.Is(err, errSessionScope) {
		t.Errorf("the refusal of the question is lost: %v", err)
	}
}

func TestAnAnswerSettlesTheCallThatWaitsOnce(t *testing.T) {
	desk := deskWithACallOf(t, "s1")
	rig := newRig(t, i18n.English, func(needs *approvecmd.Needs) { needs.Desk = desk })
	rig.must(t, i18n.English, "deny", "a1", "--reason", "not now")
	if len(desk.Waiting()) != 0 {
		t.Fatal("the call still waits")
	}
	if _, err := rig.run(t.Context(), i18n.English, "allow", "a1"); contracts.NoticeOf(err).Code != contracts.CodeRequestNotWaiting {
		t.Fatalf("a second answer = %v, want a request that no longer waits", err)
	}
}

func TestAnAnswerNamesARequestAndOneScope(t *testing.T) {
	rig := newRig(t, i18n.English)
	for _, refused := range []struct {
		argv []string
		want error
	}{
		{[]string{"allow"}, approvalview.ErrRequestMissing},
		{[]string{"deny"}, approvalview.ErrRequestMissing},
		{[]string{"allow", "a1", "--session", "--always"}, approvalview.ErrScopeConflict},
	} {
		if _, err := rig.run(t.Context(), i18n.English, refused.argv...); !errors.Is(err, refused.want) {
			t.Errorf("%v: %v, want %v", refused.argv, err, refused.want)
		}
	}
}

func TestAskPutsTheCallToTheDeskForTheSessionThatHoldsTheToken(t *testing.T) {
	var asked approval.Request
	rig := newRig(t, i18n.English, func(needs *approvecmd.Needs) {
		needs.Ask = func(_ context.Context, session string, request approval.Request) (approval.Decision, string) {
			asked = request
			return approval.Deny, "refused to " + session
		}
	})
	argv := []string{"ask", "--session", "s1", "--tool", "Bash", "--subject", "make"}
	if _, err := rig.run(t.Context(), i18n.English, argv...); !errors.Is(err, approvecmd.ErrAskUnauthenticated) {
		t.Fatalf("without a token: %v", err)
	}
	if asked.Tool != "" {
		t.Fatal("a caller without the token reached the desk")
	}
	shown, err := rig.run(authz.WithCallerToken(t.Context(), "s1-token"), i18n.English, argv...)
	if err != nil {
		t.Fatal(err)
	}
	if shown != `{"decision":"deny","reason":"refused to s1"}` || asked.Tool != "Bash" || asked.Subject != "make" {
		t.Fatalf("answer = %s for %+v", shown, asked)
	}
}

func TestTheModeIsSetAndConfirmedInTheLanguageOfTheSession(t *testing.T) {
	rig := newRig(t, i18n.English)
	if shown := rig.must(t, i18n.English, "mode", "s1", "bypass"); !strings.HasSuffix(shown, " (s1)") || rig.sessions.modes["s1"] != "bypass" {
		t.Fatalf("answer %q, modes %v", shown, rig.sessions.modes)
	}
	unrated := rig.must(t, i18n.English, "mode", "s1", "smart")
	rated := newRig(t, i18n.English, func(needs *approvecmd.Needs) { needs.RatesRisk = func() bool { return true } }).must(t, i18n.English, "mode", "s1", "smart")
	if unrated == rated {
		t.Fatalf("the smart mode answers %q whether or not a model rates the calls", rated)
	}
	for _, refused := range [][]string{{"mode"}, {"mode", "s1"}, {"mode", "s1", "sometimes"}} {
		if _, err := rig.run(t.Context(), i18n.English, refused...); err == nil {
			t.Errorf("%v is accepted", refused)
		}
	}
	if rig.sessions.modes["s1"] != "smart" {
		t.Fatalf("a refused mode changed the session to %q", rig.sessions.modes["s1"])
	}
}
