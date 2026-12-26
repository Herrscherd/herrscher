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

func TestOnlyAPairedDeviceIsARemoteOrigin(t *testing.T) {
	for name, tt := range map[string]struct {
		principal authz.Principal
		remote    bool
	}{
		"device":  {authz.DevicePrincipal("phone"), true},
		"local":   {authz.Principal{ID: authz.LocalPrincipal}, false},
		"session": {authz.SessionPrincipal("s1"), false},
		"none":    {authz.Principal{}, false},
	} {
		ctx := context.Background()
		if tt.principal.ID != "" {
			ctx = authz.WithPrincipal(ctx, tt.principal)
		}
		if got := RemoteOrigin(ctx); got != tt.remote {
			t.Errorf("%s: RemoteOrigin = %v, want %v", name, got, tt.remote)
		}
	}
}

func TestOnlyAVerifiedCallerOutsideTheMachineIsRemote(t *testing.T) {
	cases := []struct {
		name string
		ctx  context.Context
		want bool
	}{
		{"no caller", context.Background(), false},
		{"the local machine", authz.WithPrincipal(context.Background(), authz.Principal{ID: authz.LocalPrincipal}), false},
		{"a session", authz.WithPrincipal(context.Background(), authz.SessionPrincipal("work")), false},
		{"a paired device", authz.WithPrincipal(context.Background(), authz.DevicePrincipal("0123")), true},
		{"a gateway", authz.WithPrincipal(context.Background(), authz.Principal{ID: "chat:1"}), true},
		{"a claimed device only", contracts.WithPrincipal(context.Background(), authz.DevicePrefix+"0123"), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := RemoteOrigin(tc.ctx); got != tc.want {
				t.Fatalf("RemoteOrigin = %v, want %v", got, tc.want)
			}
		})
	}
}
