package host

import (
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func TestSessionRepoReadVerbsByRoleThroughTheHub(t *testing.T) {
	reg := productionRegistry(t)
	tests := []struct {
		words                 []string
		viewer, member, agent bool
	}{
		{[]string{"session", "changes"}, false, true, false},
		{[]string{"session", "commits"}, false, true, false},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.words, " "), func(t *testing.T) {
			verb := reg.Index().Verb(tt.words)
			principal := authz.Principal{ID: "chat:1"}
			req := authz.RequestOf(verb)
			req.Principal = principal
			req.Access = reg.AccessOf(tt.words)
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
