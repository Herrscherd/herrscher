package connectioncmd

import (
	"errors"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
)

const (
	guild    = "guild"
	anasConn = backendfixture.Kind + ":ana"
)

func deskWithGuild(t *testing.T, declared ...string) *desk {
	t.Helper()
	d := newDesk(t, declared...)
	if err := d.store.CreateOrg(guild, authz.LocalPersonID); err != nil {
		t.Fatal(err)
	}
	return d
}

func (d *desk) anaJoins(role organisation.Role) {
	d.t.Helper()
	digest := organisation.InviteDigest("token")
	if err := d.store.IssueInvite(guild, role, authz.LocalPersonID, digest, noon().Add(time.Hour), noon()); err != nil {
		d.t.Fatal(err)
	}
	if _, _, err := d.store.AcceptInvite(digest, ana, noon()); err != nil {
		d.t.Fatal(err)
	}
}

func moving(connID, target string) command.Input {
	input := words(connID)
	input.Args = map[string]string{paramTo: target}
	return input
}

func (d *desk) requireOwner(connID, owner string) {
	d.t.Helper()
	if got := d.store.ConnectionOwner(connID); got != owner {
		d.t.Fatalf("owner of %s = %q, want %q", connID, got, owner)
	}
}

func TestMoveKeepsTheSharesEndsTheLeasesAndShowsTheOrganisationOwner(t *testing.T) {
	d := deskWithGuild(t, work, mainConn)
	d.lendToAna(work, contracts.LevelSend, connection.ShareOriginCommand)
	d.leases.running = []lease{{connection: work, session: "s-ana", person: ana}, {connection: mainConn, session: "s-local"}}
	moved := clitext.NewMessages().For(i18n.English).Text(clitext.HostConnectionMoved, clitext.Params{clitext.ParamID: work, clitext.ParamOwner: organisation.Owner(guild)})
	if got := d.mustRun(asOperator(t), verbMove, moving(work, " "+organisation.Owner(guild)+" ")); got != moved {
		t.Fatalf("move = %q, want %q", got, moved)
	}
	d.requireOwner(work, organisation.Owner(guild))
	if _, found := d.store.ShareOf(work, ana); !found {
		t.Fatal("the share given to ana was lost by the move")
	}
	if len(d.leases.running) != 1 || d.leases.running[0].connection != mainConn {
		t.Fatalf("leases = %+v, want only those of the moved connection ended", d.leases.running)
	}
}

func TestMoveRefusesAMemberWhoDoesNotAdministerTheTarget(t *testing.T) {
	d := deskWithGuild(t)
	d.anaJoins(organisation.RoleMember)
	d.declare(anasConn, ana)
	d.leases.running = []lease{{connection: anasConn, session: "s-ana", person: ana}}
	if _, err := d.run(asPerson(t, ana), verbMove, moving(anasConn, organisation.Owner(guild))); !errors.Is(err, organisation.ErrRole) {
		t.Fatalf("err = %v, want organisation.ErrRole", err)
	}
	d.requireOwner(anasConn, ana)
	if len(d.leases.running) != 1 {
		t.Fatal("the refused move ended the lease")
	}
}

func TestTheOwnerWhoAdministersTheTargetMovesTheConnection(t *testing.T) {
	d := deskWithGuild(t)
	d.anaJoins(organisation.RoleAdmin)
	d.declare(anasConn, ana)
	d.mustRun(asPerson(t, ana), verbMove, moving(anasConn, organisation.Owner(guild)))
	d.requireOwner(anasConn, organisation.Owner(guild))
}

func TestMoveRefusesATargetThatIsNotAnOrganisation(t *testing.T) {
	d := deskWithGuild(t, work)
	for _, target := range []string{ana, "", organisation.Owner("")} {
		if _, err := d.run(asOperator(t), verbMove, moving(work, target)); !errors.Is(err, organisation.ErrTarget) {
			t.Fatalf("move to %q: err = %v, want organisation.ErrTarget", target, err)
		}
	}
	d.requireOwner(work, authz.LocalPersonID)
}

func TestMoveRefusesAConnectionAlreadyInTheOrganisation(t *testing.T) {
	d := deskWithGuild(t, work)
	d.mustRun(asOperator(t), verbMove, moving(work, organisation.Owner(guild)))
	if _, err := d.run(asOperator(t), verbMove, moving(work, organisation.Owner(guild))); !errors.Is(err, organisation.ErrAlreadyOwns) {
		t.Fatalf("err = %v, want organisation.ErrAlreadyOwns", err)
	}
}

func TestAShareOfAdminDoesNotLetItsHolderMoveAConnection(t *testing.T) {
	d := deskWithGuild(t, work)
	d.anaJoins(organisation.RoleAdmin)
	d.lendToAna(work, contracts.LevelAdmin, connection.ShareOriginCommand)
	if _, err := d.run(asPerson(t, ana), verbMove, moving(work, organisation.Owner(guild))); !errors.Is(err, connection.ErrMoveRight) {
		t.Fatalf("err = %v, want connection.ErrMoveRight: a share never moves a connection", err)
	}
	d.requireOwner(work, authz.LocalPersonID)
}
