package manager

import (
	"errors"
	"regexp"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/projects"
)

var inviteToken = regexp.MustCompile(`[0-9a-f]{64}`)

func issuedToken(t *testing.T, res contracts.Result) string {
	t.Helper()
	text := mustText(t, res)
	token := inviteToken.FindString(text)
	if token == "" {
		t.Fatalf("the invitation carries no token: %q", text)
	}
	return token
}

func TestAnAdminInvitesAPersonWhoJoinsWithTheInvitedRole(t *testing.T) {
	h, st := governedShop(t)
	if err := st.AddPerson(organisation.Person{ID: "max", Identities: []string{"chat:3"}}); err != nil {
		t.Fatal(err)
	}
	res, err := h.projectInviteRun(asPrincipal("chat:1"), args("project", "shop", "role", "write"))
	if err != nil {
		t.Fatalf("the admin issues an invitation: %v", err)
	}
	token := issuedToken(t, res)
	if _, err := h.projectJoinRun(asPrincipal("chat:3"), contracts.Input{Rest: []string{token}}); err != nil {
		t.Fatalf("the invited person joins: %v", err)
	}
	if err := st.RequireProjectRole("shop", authz.PersonActor("max"), projects.RoleWrite); err != nil {
		t.Fatalf("max does not write: %v", err)
	}
	if !errors.Is(st.RequireProjectAdmin("shop", authz.PersonActor("max")), projects.ErrRole) {
		t.Fatal("max holds more than write")
	}
}

func TestAReadOnlyMemberCannotInviteToTheProject(t *testing.T) {
	h, _ := governedShop(t)
	_, err := h.projectInviteRun(asPrincipal("chat:2"), args("project", "shop", "role", "write"))
	if !errors.Is(err, projects.ErrRole) {
		t.Fatalf("a read-only member must not invite: got %v", err)
	}
}

func TestAnAdminRevokesAnInvitationSoItCannotBeJoined(t *testing.T) {
	h, st := governedShop(t)
	if err := st.AddPerson(organisation.Person{ID: "max", Identities: []string{"chat:3"}}); err != nil {
		t.Fatal(err)
	}
	res, err := h.projectInviteRun(asPrincipal("chat:1"), args("project", "shop", "role", "write"))
	if err != nil {
		t.Fatalf("the admin issues an invitation: %v", err)
	}
	token := issuedToken(t, res)
	if _, err := h.projectInviteRevokeRun(asPrincipal("chat:1"), contracts.Input{Rest: []string{token}}); err != nil {
		t.Fatalf("the admin revokes the invitation: %v", err)
	}
	if _, err := h.projectJoinRun(asPrincipal("chat:3"), contracts.Input{Rest: []string{token}}); !errors.Is(err, organisation.ErrInviteUnknown) {
		t.Fatalf("join with a revoked token = %v, want ErrInviteUnknown", err)
	}
}

func TestAReadOnlyMemberCannotRevokeAnInvitation(t *testing.T) {
	h, _ := governedShop(t)
	res, err := h.projectInviteRun(asPrincipal("chat:1"), args("project", "shop", "role", "write"))
	if err != nil {
		t.Fatalf("the admin issues an invitation: %v", err)
	}
	token := issuedToken(t, res)
	_, err = h.projectInviteRevokeRun(asPrincipal("chat:2"), contracts.Input{Rest: []string{token}})
	if !errors.Is(err, projects.ErrRole) {
		t.Fatalf("a read-only member revokes: got %v, want ErrRole", err)
	}
}
