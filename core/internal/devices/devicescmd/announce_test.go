package devicescmd

import (
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/devicelink"
)

type fakeAnnouncer struct {
	err error
}

func (f fakeAnnouncer) Reconcile(time.Time) error {
	return f.err
}

func pairWithAnnouncer(t *testing.T, announcer Announcer) string {
	t.Helper()
	reg, _ := deviceRegistryWith(t, Needs{Announcer: announcer})
	out, err := dispatchDevice(t, reg, "device", "pair", "--role", "viewer")
	if err != nil {
		t.Fatalf("device pair: %v", err)
	}
	return out
}

func TestDevicePairSaysWhenTheAnnouncementRuns(t *testing.T) {
	out := pairWithAnnouncer(t, fakeAnnouncer{})
	if !strings.Contains(out, "announced on the local network") {
		t.Fatalf("device pair did not say the daemon is announced:\n%s", out)
	}
}

func TestDevicePairSaysWhenDeviceAnnounceIsOff(t *testing.T) {
	out := pairWithAnnouncer(t, fakeAnnouncer{err: devicelink.ErrAnnounceDisabled})
	if !strings.Contains(out, "deviceAnnounce") {
		t.Fatalf("device pair did not name the setting that turns the announcement off:\n%s", out)
	}
}

func TestDevicePairSaysWhenNoDirectListenerCanBeAnnounced(t *testing.T) {
	out := pairWithAnnouncer(t, fakeAnnouncer{err: devicelink.ErrAnnounceNoDirect})
	if !strings.Contains(out, "not announced on the local network") {
		t.Fatalf("device pair did not say the daemon is not announced:\n%s", out)
	}
}

func TestDevicePairReportsAFailedAnnouncementWithoutFailingThePairing(t *testing.T) {
	out := pairWithAnnouncer(t, fakeAnnouncer{err: devicelink.ErrAnnounceStart})
	if pairingCodePattern.FindString(out) == "" {
		t.Fatalf("a failed announcement must not stop the pairing code:\n%s", out)
	}
	if !strings.Contains(out, "could not start") {
		t.Fatalf("device pair did not report the failed announcement:\n%s", out)
	}
}
