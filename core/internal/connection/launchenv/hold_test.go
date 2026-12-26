package launchenv_test

import (
	"context"
	"errors"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/connection/launchenv"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/keyproxy"
)

const (
	orgName      = "vsk"
	inviteDigest = "invite-ana"
)

type watchedHolder struct {
	holder  launchenv.Holder
	asked   int
	granted func()
}

func (h *watchedHolder) Hold(ctx context.Context, connID, person string, level contracts.Level) (connection.Hold, error) {
	h.asked++
	hold, err := h.holder.Hold(ctx, connID, person, level)
	if h.granted != nil {
		h.granted()
	}
	return hold, err
}

func (d *desk) watchHolds(granted func()) *watchedHolder {
	watched := &watchedHolder{holder: d.needs.Holder, granted: granted}
	d.needs.Holder = watched
	return watched
}

func openQuota(context.Context, launchenv.Credential) launchenv.Standing {
	return launchenv.Open
}

func TestALaunchAsksForItsConnectionOnce(t *testing.T) {
	d := newDesk(t)
	d.declareWithToken(t, workConnection)
	holder := d.watchHolds(nil)
	environment := d.prepare(launchenv.Launch{Connection: workConnection, Person: authz.LocalPersonID})
	if err := environment.RefuseToken(t.Context(), backendfixture.Kind, openQuota); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.Session(t.Context(), backendfixture.Kind, launchenv.Access{}); err != nil {
		t.Fatal(err)
	}
	if holder.asked != 1 {
		t.Fatalf("holder asked %d times, want 1", holder.asked)
	}
}

func TestALaunchWithoutAPersonHoldsNoConnection(t *testing.T) {
	d := newDesk(t)
	d.declareWithToken(t, workConnection)
	holder := d.watchHolds(nil)
	_, err := d.prepare(launchenv.Launch{Connection: workConnection, Session: "guest"}).Session(t.Context(), backendfixture.Kind, launchenv.Access{})
	if !errors.Is(err, authz.ErrCallerUnlinked) {
		t.Fatalf("err = %v, want authz.ErrCallerUnlinked", err)
	}
	if holder.asked != 0 {
		t.Fatal("the holder was asked for nobody")
	}
}

func requireRefusedLease(t *testing.T, d *desk, proxy *keyproxy.Proxy) {
	t.Helper()
	_, err := d.prepare(launchenv.Launch{Connection: workConnection, Session: "s-ana", Person: ana}).Session(t.Context(), backendfixture.Kind, launchenv.Access{})
	if !errors.Is(err, connection.ErrNotShared) {
		t.Fatalf("err = %v, want connection.ErrNotShared", err)
	}
	if left := proxy.RevokeConnection(workConnection); left != 0 {
		t.Fatalf("%d lease(s) left after a refused grant, want none", left)
	}
}

func TestALeaseWhoseShareLevelDroppedBeforeItsGrantIsRefused(t *testing.T) {
	d := newDesk(t)
	d.declareWithToken(t, workConnection)
	d.shareWithAna(t, workConnection, contracts.LevelSend)
	proxy := d.runProxy(t, nil)
	holder := d.watchHolds(func() { d.shareWithAna(t, workConnection, contracts.LevelRead) })
	requireRefusedLease(t, d, proxy)
	if holder.asked != 1 {
		t.Fatalf("holder asked %d times, want the share dropped after one hold", holder.asked)
	}
}

func TestALeaseLostBeforeItsGrantIsReleasedAndRefused(t *testing.T) {
	d := newDesk(t)
	d.declareWithToken(t, workConnection)
	d.moveToOrgWithAna(t)
	proxy := d.runProxy(t, nil)
	holder := d.watchHolds(func() {
		if err := d.store.LeaveOrg(orgName, ana, false); err != nil {
			t.Error(err)
		}
	})
	requireRefusedLease(t, d, proxy)
	if holder.asked != 1 {
		t.Fatalf("holder asked %d times, want the membership lost after one hold", holder.asked)
	}
}

func (d *desk) moveToOrgWithAna(t *testing.T) {
	t.Helper()
	if err := d.store.CreateOrg(orgName, authz.LocalPersonID); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := d.store.IssueInvite(orgName, organisation.RoleMember, authz.LocalPersonID, inviteDigest, now.Add(time.Hour), now); err != nil {
		t.Fatal(err)
	}
	if _, _, err := d.store.AcceptInvite(inviteDigest, ana, now); err != nil {
		t.Fatal(err)
	}
	if err := d.store.MoveConnectionToOrg(workConnection, orgName); err != nil {
		t.Fatal(err)
	}
}
