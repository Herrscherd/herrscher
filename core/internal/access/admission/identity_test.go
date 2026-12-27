package admission

import (
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func TestTheDeclaredOwnerIsLinkedThenOwns(t *testing.T) {
	scene := newWorld(t)
	scene.owner = stranger
	scene.town.roles[sam] = authz.Human(authz.RoleOperator)
	scene.mustAdmit(t, human(stranger), "role grant")
	if person := scene.town.persons[stranger]; person != authz.LocalPersonID {
		t.Errorf("the owner is linked to %q", person)
	}
	if len(scene.faults) != 0 {
		t.Errorf("faults = %v", scene.faults)
	}
}

func TestADeclaredOwnerLinkedToSomeoneElseIsNoOwner(t *testing.T) {
	scene := newWorld(t)
	scene.owner = sam
	scene.town.roles[sam] = authz.Human(authz.RoleViewer)
	scene.mustRefuseFor(t, human(sam), "role grant", authz.RefusalNeedsRole)
	if person := scene.town.persons[sam]; person != "sam" {
		t.Errorf("sam became %q", person)
	}
}

func TestAnOwnerThatCannotBeLinkedIsReported(t *testing.T) {
	scene := newWorld(t)
	scene.owner = stranger
	scene.town.unlinked = errors.New("the state is read-only")
	scene.mustRefuse(t, human(stranger), "session list", ErrIdentityUnlinked)
	if len(scene.faults) != 1 || !errors.Is(scene.faults[0], scene.town.unlinked) {
		t.Errorf("faults = %v, want the failed link", scene.faults)
	}
}

func TestTheGroupsOfALinkedPersonGiveNothing(t *testing.T) {
	scene := newWorld(t)
	scene.town.groups["dev"] = authz.RoleMember
	scene.town.roles[leo] = authz.Human(authz.RoleOwner)
	holder, err := scene.HolderOf(authz.Principal{ID: sam, Groups: []string{"dev"}})
	if err != nil || holder != authz.Human(authz.RoleViewer) {
		t.Errorf("a linked person holds %v, %v, want viewer", holder, err)
	}
	holder, err = scene.HolderOf(authz.Principal{ID: stranger, Groups: []string{"dev"}})
	if err != nil || holder != authz.Human(authz.RoleMember) {
		t.Errorf("an unlinked member of the group holds %v, %v, want member", holder, err)
	}
}

func TestADeviceNeedsALinkOnceARoleIsGiven(t *testing.T) {
	scene := newWorld(t)
	device := authz.DevicePrincipal("d1")
	if unlinked, err := scene.Unlinked(device); err != nil || unlinked {
		t.Errorf("before any role: unlinked = %v, %v", unlinked, err)
	}
	scene.town.roles[sam] = authz.Human(authz.RoleOperator)
	if unlinked, err := scene.Unlinked(device); err != nil || !unlinked {
		t.Errorf("once a role is given: unlinked = %v, %v", unlinked, err)
	}
}

func TestAGuestIsRecognisedByItsChatOnly(t *testing.T) {
	scene := newWorld(t)
	line := strings.Fields("session send --name lobby")
	if guest, err := scene.Speaker(contracts.WithPrincipal(t.Context(), stranger), line); err != nil || !guest {
		t.Errorf("someone of the chat: guest = %v, %v", guest, err)
	}
	if guest, err := scene.Speaker(contracts.WithPrincipal(t.Context(), authz.LocalPrincipal), line); guest || !errors.Is(err, ErrIdentityUnlinked) {
		t.Errorf("someone who claims to be local: guest = %v, %v, want a refusal", guest, err)
	}
	if guest, err := scene.Speaker(t.Context(), line); guest || err != nil {
		t.Errorf("nobody named: guest = %v, %v", guest, err)
	}
	if guest, err := scene.Speaker(contracts.WithPrincipal(t.Context(), leo), line); guest || err != nil {
		t.Errorf("a linked person: guest = %v, %v", guest, err)
	}
}

func TestAGuestReachesOnlyWhatBelongsToNobody(t *testing.T) {
	scene := newWorld(t)
	scene.town.owners["house"] = authz.LocalPersonID
	for session, want := range map[string]bool{"lobby": true, "house": true, "api": false} {
		if got := scene.GuestMayReach(session); got != want {
			t.Errorf("a guest reaches %s = %v, want %v", session, got, want)
		}
	}
}
