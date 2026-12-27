package admission

import (
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func TestTheLocalOperatorRunsEverything(t *testing.T) {
	scene := newWorld(t)
	for _, line := range []string{"session list", "session close --name samshop", "role grant", "approve allow a1 --always"} {
		if grant := scene.mustAdmit(t, human(authz.LocalPrincipal), line); grant.Session != "" {
			t.Errorf("%q is announced to %q, though a person ran it", line, grant.Session)
		}
	}
}

func TestACallerLinkedToNobodyIsRefused(t *testing.T) {
	scene := newWorld(t)
	scene.mustRefuse(t, human(stranger), "session list", ErrIdentityUnlinked)
	scene.town.groups["dev"] = authz.RoleMember
	mapped := authz.Principal{ID: stranger, Groups: []string{"dev"}}
	scene.mustAdmit(t, mapped, "session send --name lobby")
	scene.mustRefuse(t, mapped, "session send --name api", ErrIdentityUnlinked)
}

func TestWithoutAnyRoleOnlyTheProtectedCommandsAreRefused(t *testing.T) {
	scene := newWorld(t)
	scene.mustAdmit(t, human(leo), "session create --name new")
	scene.mustRefuse(t, human(leo), "role grant", errOwnerCommand)
	scene.mustRefuse(t, human(leo), "approve allow a1 --always", ErrScopedAnswerRole)
}

func TestARoleLimitsWhatAPersonRuns(t *testing.T) {
	scene := newWorld(t)
	scene.town.roles[sam] = authz.Human(authz.RoleMember)
	scene.mustAdmit(t, human(sam), "session send --name samshop")
	scene.mustRefuseFor(t, human(sam), "approve deny a1", authz.RefusalNeedsRole)
	scene.mustRefuseFor(t, human(sam), "session send --name api", authz.RefusalOtherPerson)
	scene.mustRefuseFor(t, human(leo), "session send --name api", authz.RefusalNeedsRole)
}

func TestAnUnreadableRoleTableRefusesTheCall(t *testing.T) {
	scene := newWorld(t)
	scene.town.failure = errors.New("role table is damaged")
	scene.mustRefuse(t, human(leo), "session list", scene.town.failure)
	scene.mustRefuse(t, authz.Principal{ID: stranger, Groups: []string{"dev"}}, "session list", scene.town.failure)
	if scene.MayRun(human(leo), []string{"session", "list"}) {
		t.Error("a caller of unknown role may run a command")
	}
}

func TestTheCheckOfTheHostRefusesBeforeTheRole(t *testing.T) {
	scene := newWorld(t)
	scene.checked = errors.New("this session is closing")
	scene.mustRefuse(t, authz.SessionPrincipal("api"), "approve deny a1", scene.checked)
	if _, err := scene.as(t, authz.SessionPrincipal("api"), "unknown command"); err != nil {
		t.Errorf("a command that does not exist = %v, want it left to the registry", err)
	}
}

func TestASessionActsOnItsOwnSubtree(t *testing.T) {
	scene := newWorld(t)
	scene.Consent = nil
	grant := scene.mustAdmit(t, authz.SessionPrincipal("api"), "session close --name worker")
	if grant.Session != "api" || grant.Means != Direct || grant.Subject != "session close --name worker" {
		t.Errorf("grant = %+v, want the call told to api", grant)
	}
	if grant = scene.mustAdmit(t, authz.SessionPrincipal("api"), "session list"); grant.Session != "" {
		t.Errorf("a read is told to %q", grant.Session)
	}
	scene.mustRefuseFor(t, authz.SessionPrincipal("worker"), "session send --name api", authz.RefusalOtherSession)
	scene.mustRefuseFor(t, authz.SessionPrincipal("api"), "session create --name new", authz.RefusalSessionCreate)
}

func TestAStewardIsToldApart(t *testing.T) {
	scene := newWorld(t)
	scene.town.roles[authz.SessionPrefix+"api"] = authz.Steward()
	if grant := scene.mustAdmit(t, authz.SessionPrincipal("api"), "session create --name api"); grant.Means != Steward {
		t.Errorf("means = %d, want the steward role", grant.Means)
	}
}

func TestASessionOfAGuestOnlyReads(t *testing.T) {
	scene := newWorld(t)
	scene.mustAdmit(t, authz.SessionPrincipal("lobby"), "session list")
	scene.mustRefuseFor(t, authz.SessionPrincipal("lobby"), "session send --name lobby", authz.RefusalNeedsRole)
}

func TestASecretIsNotShown(t *testing.T) {
	scene := newWorld(t)
	grant := scene.mustAdmit(t, authz.SessionPrincipal("api"), "session send --name api --token hunter2")
	if strings.Contains(grant.Subject, "hunter2") || !strings.HasPrefix(grant.Subject, "session send") {
		t.Errorf("the call is shown as %q", grant.Subject)
	}
}

func TestTheSubjectOfAConnectorCallIsItsOwn(t *testing.T) {
	scene := newWorld(t)
	scene.Canonical = func(path []string, _ contracts.Input) (string, bool) { return "oak " + path[1], path[1] == "send" }
	path, input, _ := scene.Commands.Index().Resolve([]string{"session", "send", "--name", "api"})
	if subject := scene.Subject(Call{Path: path, Input: input}); subject != "oak send" {
		t.Errorf("subject = %q, want the words of the connector", subject)
	}
	if target := scene.Target([]string{"session", "send", "--name", " api "}); target != "api" {
		t.Errorf("target = %q, want api", target)
	}
	for _, args := range [][]string{{"session", "list"}, {"nothing"}} {
		if target := scene.Target(args); target != "" {
			t.Errorf("%v targets %q", args, target)
		}
	}
}

func TestWhatACallerMayRunFollowsItsRole(t *testing.T) {
	scene := newWorld(t)
	watch := []string{"session", "list"}
	if scene.MayRun(human(leo), watch) {
		t.Error("a caller without a role may run a command of the daemon")
	}
	scene.town.roles[sam] = authz.Human(authz.RoleViewer)
	if !scene.MayRun(human(sam), watch) || scene.MayRun(human(sam), []string{"role", "grant"}) {
		t.Error("a viewer reads, and grants nothing")
	}
}
