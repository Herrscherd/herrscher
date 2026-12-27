package admission

import (
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/consent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

const refusedVerb = "session send"

func TestTheRefusedNoticeNamesOnlyTheVerbAndItsCause(t *testing.T) {
	broker := consent.New(consent.Needs{Messages: clitext.NewMessages(), Language: func() i18n.Language { return i18n.French }})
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
			assertRefusedNotice(t, refusedNotice(broker, tc.denial, refusedVerb), tc.want)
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
	if subject := notice.Args[0]; subject.Name() != clitext.ParamSubject || subject.Value() != refusedVerb {
		t.Fatalf("%s is %v, want the subject %q", subject.Name(), subject.Value(), refusedVerb)
	}
	if detail := notice.Args[1]; detail.Name() != clitext.ParamDetail || detail.Value() != want {
		t.Fatalf("%s is %v, want the detail %q", detail.Name(), detail.Value(), want)
	}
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

func TestASessionRunsWhatAPersonAllowed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		scene := newWorld(t)
		scene.posture = asking("leo")
		granted := make(chan Grant, 1)
		go func() {
			grant, err := scene.as(t, authz.SessionPrincipal("api"), "session create --name api")
			if err != nil {
				t.Errorf("an allowed call is refused: %v", err)
			}
			granted <- grant
		}()
		synctest.Wait()
		if !scene.desk.Settle("a1", approvaldesk.Answer{Scope: approvaldesk.Once}) {
			t.Fatal("nobody was asked")
		}
		if grant := <-granted; grant.Session != "api" || grant.Means != Asked || grant.Subject != "session create --name api" {
			t.Errorf("grant = %+v, want the call told as asked", grant)
		}
		if len(scene.told) != 0 {
			t.Errorf("an allowed call is announced as refused: %v", scene.told)
		}
	})
}

func TestARefusedCallIsToldToItsSession(t *testing.T) {
	scene := newWorld(t)
	scene.posture = consent.Posture{Policy: approval.Policy{{Decision: approval.Deny, Tool: "*"}}}
	_, err := scene.as(t, authz.SessionPrincipal("api"), "session create --name api")
	if denied, found := errors.AsType[*DeniedError](err); !found || !strings.Contains(denied.Reason, "session create --name api") {
		t.Fatalf("refusal = %v, want the call named", err)
	}
	if len(scene.told) != 1 || scene.told[0].Code != contracts.CodeSelfToolsRefused {
		t.Fatalf("told = %v, want one refusal", scene.told)
	}
}

func TestNobodyIsAskedForACommandNoSessionRuns(t *testing.T) {
	scene := newWorld(t)
	scene.mustRefuseFor(t, authz.SessionPrincipal("api"), "role grant", authz.RefusalNeverForSession)
	scene.mustRefuseFor(t, authz.SessionPrincipal("api"), "session close --name samshop", authz.RefusalOtherSession)
}
