package organisationcmd_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/localized"
)

type keyedError interface {
	error
	Key() localized.Key
}

func requireKey(t *testing.T, err error, want clitext.Key) {
	t.Helper()
	keyed, found := errors.AsType[keyedError](err)
	if !found || keyed.Key() != want {
		t.Fatalf("err = %v, want the message %q", err, want)
	}
}

func TestTheCreatorAdministersTheOrganisation(t *testing.T) {
	opened := newDesk(t)
	if text := opened.must(t, admin, "org", "create", acme); !strings.Contains(text, acme) {
		t.Fatalf("reply %q does not name the organisation", text)
	}
	if role, held := opened.store.OrgRoleOf(acme, admin); !held || role != organisation.RoleAdmin {
		t.Fatalf("creator = %q (member %v), want an admin", role, held)
	}
	if _, err := opened.as(t, admin, "org", "create", acme); !errors.Is(err, organisation.ErrExists) {
		t.Fatalf("second create = %v, want ErrExists", err)
	}
}

func TestAMissingOrMalformedNameIsRefused(t *testing.T) {
	opened := newDesk(t)
	_, err := opened.as(t, admin, "org", "create")
	requireKey(t, err, clitext.OrgNameMissing)
	for _, name := range []string{"two words", "a:b"} {
		_, err := opened.as(t, admin, "org", "create", name)
		requireKey(t, err, clitext.OrgNameInvalid)
	}
}

func TestAnInvitationJoinsOnceWithItsRole(t *testing.T) {
	opened := acmeDesk(t)
	token := opened.invited(t, "--role", "admin")
	if text := opened.must(t, "bob", "org", "join", token); !strings.Contains(text, acme) {
		t.Fatalf("reply %q does not name the organisation", text)
	}
	if role, _ := opened.store.OrgRoleOf(acme, "bob"); role != organisation.RoleAdmin {
		t.Fatalf("joined as %q, want admin", role)
	}
	if _, err := opened.as(t, "carol", "org", "join", token); !errors.Is(err, organisation.ErrInviteUnknown) {
		t.Fatalf("second use = %v, want ErrInviteUnknown", err)
	}
}

func TestAnInvitationWarnsItsHolderAndLastsADay(t *testing.T) {
	opened := acmeDesk(t)
	text := opened.must(t, admin, "org", "invite", acme)
	if !strings.Contains(text, "gives access to whoever holds it") {
		t.Fatalf("invitation %q lacks the warning", text)
	}
	opened.now = opened.now.Add(24*time.Hour + time.Minute)
	if _, err := opened.as(t, "bob", "org", "join", tokenIn(t, text)); !errors.Is(err, organisation.ErrInviteExpired) {
		t.Fatalf("join a day later = %v, want ErrInviteExpired", err)
	}
}

func TestJoiningNeedsAToken(t *testing.T) {
	_, err := newDesk(t).as(t, member, "org", "join")
	requireKey(t, err, clitext.OrgTokenMissing)
}

func TestAnUnknownRoleWordIsAnsweredWithTheOnesAccepted(t *testing.T) {
	_, err := acmeDesk(t).as(t, admin, "org", "invite", acme, "--role", "intrus")
	if !errors.Is(err, organisation.ErrRoleWord) {
		t.Fatalf("err = %v, want ErrRoleWord", err)
	}
	for _, name := range organisation.RoleNames() {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("refusal %q does not name %q", err, name)
		}
	}
}

func TestOnlyAnAdministratorInvitesAndRemoves(t *testing.T) {
	opened := acmeDesk(t)
	for _, argv := range [][]string{{"org", "invite", acme}, {"org", "remove", acme, admin}} {
		if _, err := opened.as(t, member, argv...); !errors.Is(err, organisation.ErrRole) {
			t.Errorf("%v as a member = %v, want ErrRole", argv, err)
		}
	}
}

func TestTheMembersAreListedToAMemberOnly(t *testing.T) {
	opened := acmeDesk(t)
	text := opened.must(t, member, "org", "members", acme)
	if !strings.Contains(text, member) || !strings.Contains(text, admin) {
		t.Fatalf("members %q lack one of the two", text)
	}
	if _, err := opened.as(t, "carol", "org", "members", acme); !errors.Is(err, organisation.ErrNotMember) {
		t.Fatalf("a stranger = %v, want ErrNotMember", err)
	}
}

func TestADepartureEndsWhatThePersonWasLent(t *testing.T) {
	departures := map[string][]string{
		member: {"org", "leave", acme},
		admin:  {"org", "remove", acme, member},
	}
	for person, argv := range departures {
		opened := acmeDesk(t)
		opened.ownsConnection(t)
		opened.must(t, person, argv...)
		if _, held := opened.store.OrgRoleOf(acme, member); held {
			t.Errorf("%v: the member is still in", argv)
		}
		if want := []string{connection + " " + member}; !slices.Equal(opened.leases.ended, want) {
			t.Errorf("%v: leases ended = %v, want %v", argv, opened.leases.ended, want)
		}
		if owner := opened.store.ConnectionOwner(connection); owner != organisation.Owner(acme) {
			t.Errorf("%v: the connection went to %q", argv, owner)
		}
	}
}

func TestARefusedDepartureEndsNothing(t *testing.T) {
	opened := acmeDesk(t)
	opened.ownsConnection(t)
	for _, argv := range [][]string{{"org", "leave", acme}, {"org", "remove", acme, admin}} {
		if _, err := opened.as(t, admin, argv...); !errors.Is(err, organisation.ErrLastAdmin) {
			t.Errorf("%v = %v, want ErrLastAdmin", argv, err)
		}
	}
	if len(opened.leases.ended) != 0 {
		t.Errorf("leases ended = %v, want none", opened.leases.ended)
	}
}

func TestRemovingNeedsAMember(t *testing.T) {
	_, err := acmeDesk(t).as(t, admin, "org", "remove", acme)
	requireKey(t, err, clitext.OrgMemberMissing)
}
