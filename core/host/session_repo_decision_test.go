package host

import (
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func TestSessionRepoReadVerbsDecideByRole(t *testing.T) {
	reg := productionRegistry(t)
	tests := []struct {
		words                 []string
		viewer, member, agent bool
	}{
		{[]string{"session", "changes"}, false, true, false},
		{[]string{"session", "files"}, false, true, false},
		{[]string{"session", "commits"}, false, true, false},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.words, " "), func(t *testing.T) {
			verb := reg.Index().Verb(tt.words)
			principal := authz.Principal{ID: "chat:1"}
			req := authz.RequestOf(verb)
			req.Principal = principal
			if ok, why := authz.Decide(req, authz.Human(authz.RoleViewer)); ok != tt.viewer {
				t.Fatalf("viewer = %v, want %v: %+v", ok, tt.viewer, why)
			}
			if ok, why := authz.Decide(req, authz.Human(authz.RoleMember)); ok != tt.member {
				t.Fatalf("member = %v, want %v: %+v", ok, tt.member, why)
			}
			if ok, why := authz.Decide(req, authz.Agent()); ok != tt.agent {
				t.Fatalf("agent = %v, want %v: %+v", ok, tt.agent, why)
			}
		})
	}
}

func TestSessionRepoWritesRefuseAnotherSessionForStewards(t *testing.T) {
	reg := productionRegistry(t)
	for _, words := range [][]string{
		{"session", "commit"},
		{"session", "push"},
		{"session", "revert"},
		{"session", "fork"},
		{"session", "rewind"},
		{"session", "undo"},
	} {
		t.Run(strings.Join(words, " "), func(t *testing.T) {
			req := authz.RequestOf(reg.Index().Verb(words))
			req.Principal = authz.SessionPrincipal("lead")
			req.Subject = authz.Subject{Session: "other"}
			ok, why := authz.Decide(req, authz.Steward())
			if ok || why.Kind != authz.RefusalOtherSession {
				t.Fatalf("steward on another session: ok=%v refusal=%+v, want other-session", ok, why)
			}
		})
	}
}

func TestSessionRepoWritesEscalateAgentOwnSession(t *testing.T) {
	reg := productionRegistry(t)
	for _, words := range [][]string{
		{"session", "commit"},
		{"session", "push"},
		{"session", "revert"},
		{"session", "fork"},
		{"session", "rewind"},
		{"session", "undo"},
	} {
		t.Run(strings.Join(words, " "), func(t *testing.T) {
			req := authz.RequestOf(reg.Index().Verb(words))
			req.Principal = authz.SessionPrincipal("lead")
			req.Subject = authz.Subject{Session: "lead", InSubtree: true}
			if ok, why := authz.Decide(req, authz.Agent()); ok {
				t.Fatalf("agent on its own session ran a write without the operator: %+v", why)
			}
			if !authz.Escalable(req, authz.Agent()) {
				t.Fatal("agent refusal on its own session is not escalable to the operator")
			}
		})
	}
}

func TestSessionRepoVerbsAreAnnouncedToTheirSession(t *testing.T) {
	reg := productionRegistry(t)
	for _, verb := range []string{"git", "commit", "commits", "changes", "push", "revert", "checkpoints", "rewind", "undo", "fork"} {
		words := []string{"session", verb}
		t.Run(strings.Join(words, " "), func(t *testing.T) {
			if !admission.Announced(reg.Index(), words) {
				t.Fatalf("%v is not announced to the session that runs it", words)
			}
		})
	}
}
