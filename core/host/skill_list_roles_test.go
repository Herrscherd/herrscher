package host

import (
	"context"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func TestTheSkillListIsAdmittedToEveryHumanRoleAndRefusedWithoutOne(t *testing.T) {
	cases := []struct {
		name     string
		role     string
		admitted bool
	}{
		{"viewer", "viewer", true},
		{"member", "member", true},
		{"operator", "operator", true},
		{"without a role", "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var roles map[string]string
			if c.role != "" {
				roles = map[string]string{"chat:1": c.role}
			}
			h := skillApproveHub(t, authzState(t, nil, roles))
			ctx := context.WithValue(context.Background(), corePrincipalKey{}, authz.Principal{ID: "chat:1"})
			_, err := h.authorize(ctx, []string{"skill", "list"})
			if got := err == nil; got != c.admitted {
				t.Fatalf("skill list for %s: admitted = %v (err %v), want %v", c.name, got, err, c.admitted)
			}
		})
	}
}
