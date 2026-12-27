package host

import (
	"context"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func assertAnnouncedToItsSession(t *testing.T, args []string) {
	t.Helper()
	h := coordHubLinked(t, "sam", "operator", args[:2])
	ctx := authz.WithPrincipal(context.Background(), authz.SessionPrincipal("revue"))
	adm, err := judgedByTheTree(ctx, t, h, args)
	if err != nil {
		t.Fatalf("%v was refused for the agent of its own session: %v", args, err)
	}
	if adm.Means != admission.Direct {
		t.Fatalf("%v was admitted as %d, want a direct write of the agent's own session", args, adm.Means)
	}
	if adm.Session != "revue" {
		t.Fatalf("%v was admitted with session %q, want it announced to revue", args, adm.Session)
	}
}

func assertNeverAdmittedDirectlyForItsAgent(t *testing.T, args []string) {
	t.Helper()
	h := coordHubLinked(t, "sam", "operator", args[:2])
	ctx := authz.WithPrincipal(context.Background(), authz.SessionPrincipal("revue"))
	refusedOrAsked(ctx, t, h, args)
}

func TestASeedOfTheAgentsOwnSessionIsAnnouncedToIt(t *testing.T) {
	assertAnnouncedToItsSession(t, []string{"session", "seed", "--name", "revue", "--task", "bonjour"})
}

func TestASendOfTheAgentsOwnSessionIsAnnouncedToIt(t *testing.T) {
	assertAnnouncedToItsSession(t, []string{"session", "send", "--name", "revue", "--text", "bonjour"})
}

func TestAHandoffOfTheAgentsOwnSessionIsAnnouncedToIt(t *testing.T) {
	assertAnnouncedToItsSession(t, []string{"session", "handoff", "--name", "revue"})
}

func TestAPickOfTheAgentsOwnSessionIsNeverAdmittedDirectly(t *testing.T) {
	assertNeverAdmittedDirectlyForItsAgent(t, []string{"session", "pick", "--name", "revue", "--value", "1"})
}

func TestASeenOfTheAgentsOwnSessionIsNeverAdmittedDirectly(t *testing.T) {
	assertNeverAdmittedDirectlyForItsAgent(t, []string{"session", "seen", "--name", "revue"})
}

func TestAFollowOfTheAgentsOwnSessionIsNeverAdmittedDirectly(t *testing.T) {
	assertNeverAdmittedDirectlyForItsAgent(t, []string{"session", "follow", "--name", "revue", "--gateway", followProbeKind})
}

func TestAnUnfollowOfTheAgentsOwnSessionIsNeverAdmittedDirectly(t *testing.T) {
	assertNeverAdmittedDirectlyForItsAgent(t, []string{"session", "unfollow", "--name", "revue", "--gateway", followProbeKind})
}

func TestAStewardOfLeadWritesIntoItsWorkerSession(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "lead"}, {Name: "worker", Parent: "lead"}}, map[string]string{authz.SessionPrefix + "lead": "steward"})
	h := authzHub(t, st, []string{"session", "send"})
	ctx := authz.WithPrincipal(context.Background(), authz.SessionPrincipal("lead"))
	if err := admittedWithoutAQuestion(ctx, t, h, []string{"session", "send", "--name", "worker", "--text", "bonjour"}); err != nil {
		t.Fatalf("a steward was refused a write into its worker session: %v", err)
	}
}

func TestAStewardOfLeadCannotWriteIntoASessionOutsideItsSubtree(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "lead"}, {Name: "release"}}, map[string]string{authz.SessionPrefix + "lead": "steward"})
	h := authzHub(t, st, []string{"session", "send"})
	ctx := authz.WithPrincipal(context.Background(), authz.SessionPrincipal("lead"))
	refusedOrAsked(ctx, t, h, []string{"session", "send", "--name", "release", "--text", "bonjour"})
}

func TestARejectedFlagCarryingASecretIsNeverDisplayed(t *testing.T) {
	h := redactionHub(t)
	for _, args := range [][]string{
		{"session", "send", "--name", "revue", "--bogus", "hunter2", "--text", "bonjour"},
		{"session", "send", "--bogus", "hunter2", "--name", "revue", "--text", "bonjour"},
		{"session", "send", "--name", "revue", "--text", "bonjour", "--bogus=hunter2"},
		{"session", "follow", "--bogus", "hunter2", "--name", "revue", "--gateway", followProbeKind},
	} {
		if got := shownFor(t, h, args...); strings.Contains(got, "hunter2") {
			t.Fatalf("%v displays the rejected value: %q", args, got)
		}
	}
}
