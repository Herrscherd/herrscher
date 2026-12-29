package sessioncmd

import (
	"context"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestASessionStartedByAnIdentityBelongsToItsPerson(t *testing.T) {
	h, _, _ := homedRenamedHandler(t)
	if err := h.st.AddPerson(organisation.Person{ID: "sam", Identities: []string{"chat:1"}}); err != nil {
		t.Fatal(err)
	}
	ctx := contracts.WithPrincipal(context.Background(), "chat:1")
	if _, err := h.needs().create(ctx, args("name", "alpha")); err != nil {
		t.Fatalf("create alpha: %v", err)
	}
	if got := h.st.PersonOfSession("alpha"); got != "sam" {
		t.Fatalf("alpha belongs to %q, want sam", got)
	}
}

func TestASessionStartedWithoutAnIdentityBelongsToTheLocalPerson(t *testing.T) {
	h, _, _ := homedRenamedHandler(t)
	if _, err := h.needs().create(localCtx(), args("name", "alpha")); err != nil {
		t.Fatalf("create alpha: %v", err)
	}
	if got := h.st.PersonOfSession("alpha"); got != authz.LocalPersonID {
		t.Fatalf("alpha belongs to %q, want local", got)
	}
}

func TestASessionStartedByAnUnlinkedDeviceBelongsToTheLocalPersonAndAnotherPersonCannotClose(t *testing.T) {
	h, _, _ := homedRenamedHandler(t)
	if err := h.st.AddPerson(organisation.Person{ID: "sam", Identities: []string{"chat:1"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.needs().create(asPrincipal(authz.DevicePrefix+"phone"), args("name", "alpha")); err != nil {
		t.Fatalf("create alpha: %v", err)
	}
	owner := h.st.PersonOfSession("alpha")
	if owner != authz.LocalPersonID {
		t.Fatalf("alpha belongs to %q, want local", owner)
	}
	req := authz.RequestOf(sessionVerb(t, h, "close"))
	req.Principal, req.Person, req.Subject = authz.Principal{ID: "chat:1"}, "sam", authz.Subject{Person: owner}
	ok, why := authz.Decide(req, authz.Human(authz.RoleOwner))
	if ok || why.Kind != authz.RefusalOtherPerson {
		t.Fatalf("sam closes the device's session: Decide = %v, %+v; want refused as another person", ok, why)
	}
}

func TestASessionStartedByAnUnlinkedIdentityIsAGuest(t *testing.T) {
	h, _, _ := homedRenamedHandler(t)
	ctx := contracts.WithPrincipal(context.Background(), "chat:9")
	if _, err := h.needs().create(ctx, args("name", "alpha")); err != nil {
		t.Fatalf("create alpha: %v", err)
	}
	if !h.st.IsGuestSession("alpha") {
		t.Fatal("a session opened by an identity nobody linked must run as a guest")
	}
}

func TestASessionOpenedBySessionOfAGuestIsAGuestWithoutPerson(t *testing.T) {
	h, _, _ := homedRenamedHandler(t)
	if err := h.st.AddSessionInSlot(state.Session{Name: "guest", Guest: true}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := h.needs().create(asPrincipal(authz.SessionPrefix+"guest"), args("name", "child")); err != nil {
		t.Fatalf("create child: %v", err)
	}
	if !h.st.IsGuestSession("child") {
		t.Fatal("a session opened by a guest session must be a guest")
	}
	if got := h.st.PersonOfSession("child"); got != "" {
		t.Fatalf("child belongs to %q, want no person", got)
	}
}

func TestASessionStartedByALinkedIdentityIsNotAGuest(t *testing.T) {
	h, _, _ := homedRenamedHandler(t)
	if err := h.st.AddPerson(organisation.Person{ID: "sam", Identities: []string{"chat:1"}}); err != nil {
		t.Fatal(err)
	}
	for _, principal := range []string{authz.LocalPrincipal, "chat:1", "session:parent", "device:phone"} {
		ctx := contracts.WithPrincipal(context.Background(), principal)
		name := "alpha" + principal
		name = strings.NewReplacer(":", "-").Replace(name)
		if _, err := h.needs().create(ctx, args("name", name)); err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		if h.st.IsGuestSession(name) {
			t.Fatalf("a session opened by %q must not be a guest", principal)
		}
	}
}

func sessionVerb(t *testing.T, h *stage, verb string) authz.Verb {
	t.Helper()
	leaves, err := LifecycleCommands(h.needs())
	if err != nil {
		t.Fatal(err)
	}
	const session = "session"
	family, err := command.ParseName(session)
	if err != nil {
		t.Fatal(err)
	}
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := reg.Mount(command.Native(), command.Family(family, contracts.RoleOperator, leaves...)); err != nil {
		t.Fatal(err)
	}
	return reg.Index().Verb([]string{session, verb})
}
