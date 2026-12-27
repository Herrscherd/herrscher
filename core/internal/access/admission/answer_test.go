package admission

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalview"
	"github.com/Herrscherd/herrscher/core/internal/approval/consent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func asking(person string) consent.Posture {
	return consent.Posture{Policy: approval.Policy{{Decision: approval.Ask, Tool: "*"}}, Person: person, Wait: time.Minute}
}

func (w *world) ask(t *testing.T, request approval.Request) <-chan approval.Decision {
	t.Helper()
	decided := make(chan approval.Decision, 1)
	go func() {
		decision, _ := w.Consent.Decide(t.Context(), "api", request)
		decided <- decision
	}()
	synctest.Wait()
	return decided
}

func (w *world) close(t *testing.T, decided <-chan approval.Decision) {
	t.Helper()
	if !w.desk.Settle("a1", approvaldesk.Answer{Scope: approvaldesk.Refused}) {
		t.Fatal("nothing waited for a person")
	}
	<-decided
}

func TestAnApprovalIsAnsweredByThePersonItNames(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		scene := newWorld(t)
		scene.town.roles[leo], scene.town.roles[sam] = authz.Human(authz.RoleOperator), authz.Human(authz.RoleOperator)
		scene.posture = asking("leo")
		decided := scene.ask(t, approval.Request{Tool: "Bash", Subject: "make test"})
		for _, line := range []string{"approve deny a1", "approve allow a1", "session pick --name samshop --value " + approvalview.Pick("a1", approvaldesk.Once)} {
			_, err := scene.as(t, human(sam), line)
			if refused, found := errors.AsType[*PersonError](err); !found || refused.Person != "leo" {
				t.Errorf("sam answered %q: %v, want leo named", line, err)
			}
		}
		scene.mustAdmit(t, human(leo), "approve allow a1")
		scene.close(t, decided)
	})
}

func TestARequestAboutRolesIsAnsweredByTheOwner(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		scene := newWorld(t)
		scene.town.roles[leo] = authz.Human(authz.RoleOperator)
		scene.posture = asking("leo")
		decided := scene.ask(t, approval.Request{Tool: "Bash", Subject: "herrscher role grant"})
		scene.mustRefuse(t, human(leo), "approve allow a1", ErrHumanAnswerRole)
		scene.town.roles[leo] = authz.Human(authz.RoleOwner)
		scene.mustAdmit(t, human(leo), "approve allow a1")
		scene.close(t, decided)
	})
}

func TestAStandingAnswerNeedsARoleThatStands(t *testing.T) {
	scene := newWorld(t)
	scene.town.roles[leo] = authz.Human(authz.RoleMember)
	always := approvalview.Pick("a1", approvaldesk.Always)
	scene.mustRefuse(t, human(leo), "session pick --name api --value "+always, ErrScopedAnswerRole)
	scene.town.roles[leo] = authz.Human(authz.RoleOperator)
	scene.mustAdmit(t, human(leo), "session pick --name api --value "+always)
}

func TestAnAnswerThatNamesNoRequestIsRefused(t *testing.T) {
	scene := newWorld(t)
	scene.mustRefuse(t, human(leo), "approve allow", approvalview.ErrRequestMissing)
	scene.mustRefuse(t, human(leo), "approve allow a1 --always --session", approvalview.ErrScopeConflict)
}

func TestAQuestionAboutAConnectionIsAnsweredByAnyoneButASession(t *testing.T) {
	scene := newWorld(t)
	scene.town.roles[leo] = authz.Human(authz.RoleMember)
	for _, line := range []string{"session pick --name api --value " + answer, "approve allow " + question, "approve deny " + question} {
		scene.mustAdmit(t, human(leo), line)
		scene.mustRefuseFor(t, authz.SessionPrincipal("api"), line, authz.RefusalNeverForSession)
	}
	scene.mustRefuseFor(t, human(leo), "approve deny q2", authz.RefusalNeedsRole)
}

func TestAGuestPicksAPlainChoiceWhereItMayWrite(t *testing.T) {
	scene := newWorld(t)
	scene.mustAdmit(t, human(stranger), "session pick --name lobby --value yes")
	for _, line := range []string{
		"session pick --name api --value yes",
		"session pick --name lobby --value " + answer,
		"session pick --name lobby --value " + approvalview.Pick("a1", approvaldesk.Once),
		"session send --name lobby",
	} {
		scene.mustRefuse(t, human(stranger), line, ErrIdentityUnlinked)
	}
	claimed := contracts.WithPrincipal(t.Context(), authz.LocalPrincipal)
	if _, err := scene.Authorize(claimed, []string{"session", "pick", "--name", "lobby", "--value", "yes"}); !errors.Is(err, ErrIdentityUnlinked) {
		t.Errorf("someone who claims to be local picked: %v", err)
	}
}

func TestAPlainChoiceIsJudgedAsAMessage(t *testing.T) {
	scene := newWorld(t)
	scene.town.roles[sam] = authz.Human(authz.RoleViewer)
	_, err := scene.as(t, human(sam), "session pick --name samshop --value yes")
	denied, found := errors.AsType[*DeniedError](err)
	if !found || denied.Refusal.Verb != "session send" {
		t.Errorf("a viewer picked: %v, want the refusal of session send", err)
	}
}
