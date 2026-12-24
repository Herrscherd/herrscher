package host

import (
	"io"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
)

const refusedVerb = "session send"

func TestTheRefusedNoticeNamesOnlyTheVerbAndItsCause(t *testing.T) {
	desk := newApprovalDesk(clitext.NewMessages(), fixedLanguage(i18n.French), io.Discard, nil, nil, nil, nil)
	for _, tc := range []struct {
		name   string
		denial approvaldesk.Denial
		want   string
	}{
		{name: "timeout", denial: approvaldesk.Denial{Cause: approvaldesk.ByTimeout, Wait: 20 * time.Millisecond}, want: "personne n'a répondu dans 20ms, donc session send est refusé"},
		{name: "policy", denial: approvaldesk.Denial{Cause: approvaldesk.ByPolicy}, want: "session send a été refusé par la politique"},
		{name: "plan", denial: approvaldesk.Denial{Cause: approvaldesk.ByPlanMode}, want: "session send a été refusé : cette session est en mode plan, qui ne fait que lire ; écrivez le plan, l'opérateur le valide avant toute écriture"},
		{name: "fleet", denial: approvaldesk.Denial{Cause: approvaldesk.ByFullDesk, Limit: 40}, want: "session send a été refusé : 40 appels d'outils de la flotte sont déjà en attente d'un humain, c'est la limite ; chaque réponse libère une place"},
		{name: "operator without a reason", denial: approvaldesk.Denial{Cause: approvaldesk.ByPerson}, want: "session send a été refusé par l'opérateur"},
		{name: "operator with a reason", denial: approvaldesk.Denial{Cause: approvaldesk.ByPerson, Reason: "utilise make clean"}, want: "session send a été refusé par l'opérateur : utilise make clean"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertRefusedNotice(t, selfToolsRefusedNotice(desk, tc.denial, refusedVerb), tc.want)
		})
	}
}

func assertRefusedNotice(t *testing.T, notice contracts.Notice, want string) {
	t.Helper()
	if notice.Code != contracts.CodeSelfToolsRefused {
		t.Fatalf("code %v, want the self tools refusal", notice.Code)
	}
	if len(notice.Args) != 2 {
		t.Fatalf("notice carries %d arguments, want the verb and the cause only", len(notice.Args))
	}
	if got := noticeArg(t, notice, clitext.ParamSubject); got != refusedVerb {
		t.Fatalf("subject %q, want %q", got, refusedVerb)
	}
	if got := noticeArg(t, notice, clitext.ParamDetail); got != want {
		t.Fatalf("detail %q, want %q", got, want)
	}
}

func noticeArg(t *testing.T, notice contracts.Notice, name string) string {
	t.Helper()
	for _, arg := range notice.Args {
		if arg.Name() != name {
			continue
		}
		if value, ok := arg.Value().(string); ok {
			return value
		}
		t.Fatalf("argument %s is not text", name)
	}
	t.Fatalf("the notice has no %s argument", name)
	return ""
}

func TestTheRefusedCauseDropsTheHostHeadTheGatewayAlreadyWrites(t *testing.T) {
	for text, want := range map[string]string{
		"herrscher: nobody answered within 1s, so session send was denied": "nobody answered within 1s, so session send was denied",
		"herrscher : session send a été refusé par la politique":           "session send a été refusé par la politique",
		"session send was denied by policy":                                "session send was denied by policy",
	} {
		if got := withoutHostHead(text); got != want {
			t.Fatalf("withoutHostHead(%q) = %q, want %q", text, got, want)
		}
	}
}
