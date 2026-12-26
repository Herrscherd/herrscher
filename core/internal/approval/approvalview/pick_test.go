package approvalview

import (
	"context"
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func offered(request approval.Request) map[approvaldesk.Scope]string {
	labels := make(map[approvaldesk.Scope]string)
	for _, choice := range Choices("a1", request) {
		if _, answer, ok := ParsePick(choice.Value); ok {
			labels[answer.Scope] = choice.Label
		}
	}
	return labels
}

func TestAPersonIsOfferedEveryAnswer(t *testing.T) {
	got := offered(approval.Request{Tool: "Bash", Subject: "git push origin feat/x"})
	want := map[approvaldesk.Scope]string{
		approvaldesk.Once:       "allow",
		approvaldesk.ForSession: "allow-session",
		approvaldesk.Always:     "allow-always Bash(git push origin feat/x)",
		approvaldesk.Refused:    "deny",
	}
	if len(got) != len(want) {
		t.Fatalf("offered %v, want %v", got, want)
	}
	for scope, label := range want {
		if got[scope] != label {
			t.Errorf("the label of %v = %q, want %q", scope, got[scope], label)
		}
	}
}

func TestARequestThatHidesItsSubjectIsNotOfferedForGood(t *testing.T) {
	got := offered(maskedVerb())
	if _, always := got[approvaldesk.Always]; always || len(got) != len(approvaldesk.Scopes())-1 {
		t.Fatalf("offered %v, want every answer except the one that writes a rule", got)
	}
	for _, label := range got {
		if strings.Contains(label, secret) {
			t.Errorf("the label %q carries the secret", label)
		}
	}
}

func TestAPickIsReadAsItWasWritten(t *testing.T) {
	for _, scope := range approvaldesk.Scopes() {
		value := Pick("a1", scope)
		id, answer, ok := ParsePick(value)
		if !ok || !IsPick(value) || id != "a1" || answer.Scope != scope || answer.Reason != "" {
			t.Errorf("%q is read as %q, %+v, %v", value, id, answer, ok)
		}
	}
	_, answer, ok := ParsePick(Pick("a1", approvaldesk.Refused) + ": use make clean: it is safer ")
	if !ok || answer.Reason != "use make clean: it is safer" {
		t.Errorf("the reason is read as %q, %v", answer.Reason, ok)
	}
}

func TestAPickThatAnswersNothingIsRefused(t *testing.T) {
	desk := approvaldesk.New(approvaldesk.Needs{})
	for _, tt := range []struct {
		value string
		want  contracts.Code
	}{
		{value: pickPrefix, want: contracts.CodeApprovalPickMalformed},
		{value: pickPrefix + "a1", want: contracts.CodeApprovalPickMalformed},
		{value: pickPrefix + "a1:bogus", want: contracts.CodeApprovalPickMalformed},
		{value: Pick("a1", approvaldesk.Once), want: contracts.CodeRequestNotWaiting},
	} {
		taken, err := AnswerPick(clitext.NewMessages(), desk, "s1", tt.value, false)
		if taken || contracts.NoticeOf(err).Code != tt.want {
			t.Errorf("%q: taken %v, %v, want the refusal %v", tt.value, taken, err, tt.want)
		}
	}
	if _, err := AnswerPick(clitext.NewMessages(), desk, "s1", pickPrefix+"a1", false); !errors.Is(err, ErrPickMalformed) {
		t.Errorf("err = %v, want ErrPickMalformed", err)
	}
	if taken, err := AnswerPick(clitext.NewMessages(), desk, "s1", "another menu", false); taken || err != nil {
		t.Errorf("the value of another menu = %v, %v, want it left alone", taken, err)
	}
}

func TestARequestThatNoLongerWaitsIsNamedInTheLanguageOfTheReader(t *testing.T) {
	messages := clitext.NewMessages()
	err := NotWaiting(messages, "abc")
	for lang, want := range map[i18n.Language]string{
		i18n.English: `no request "abc" is waiting`,
		i18n.French:  "aucune demande « abc » n'attend de réponse",
	} {
		if text, ok := messages.ErrorText(lang, err); !ok || !strings.Contains(text, want) {
			t.Errorf("%v: %q, want it to contain %q", lang, text, want)
		}
	}
}

func TestOnlyAVerifiedCallerOutsideTheMachineIsRemote(t *testing.T) {
	verified := func(caller authz.Principal) func(context.Context) context.Context {
		return func(ctx context.Context) context.Context { return authz.WithPrincipal(ctx, caller) }
	}
	for name, tc := range map[string]struct {
		calledBy func(context.Context) context.Context
		want     bool
	}{
		"no caller":         {func(ctx context.Context) context.Context { return ctx }, false},
		"the local machine": {verified(authz.Principal{ID: authz.LocalPrincipal}), false},
		"a session":         {verified(authz.SessionPrincipal("work")), false},
		"a paired device":   {verified(authz.DevicePrincipal("0123")), true},
		"a gateway":         {verified(authz.Principal{ID: "chat:1"}), true},
		"a claimed device only": {func(ctx context.Context) context.Context {
			return contracts.WithPrincipal(ctx, authz.DevicePrefix+"0123")
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := RemoteOrigin(tc.calledBy(t.Context())); got != tc.want {
				t.Fatalf("RemoteOrigin = %v, want %v", got, tc.want)
			}
		})
	}
}
