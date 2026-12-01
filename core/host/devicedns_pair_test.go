package host

import (
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type fakeAnnouncer struct {
	err error
}

func (f fakeAnnouncer) Reconcile(time.Time) error {
	return f.err
}

func pairWithAnnouncer(t *testing.T, announce pairingAnnouncer) string {
	t.Helper()
	st, err := state.LoadState(t.TempDir() + "/state.json")
	if err != nil {
		t.Fatal(err)
	}
	reg := cli.NewRegistry(clitext.NewMessages())
	if registerErr := addDeviceCommands(reg, clitext.NewMessages(), fixedLanguage(i18n.English), st, time.Now, listeningDevices, announce); registerErr != nil {
		t.Fatal(registerErr)
	}
	out, err := dispatchDevice(t, reg, "device", "pair", "--role", "observer")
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
	out := pairWithAnnouncer(t, fakeAnnouncer{err: errAnnounceDisabled})
	if !strings.Contains(out, "deviceAnnounce") {
		t.Fatalf("device pair did not name the setting that turns the announcement off:\n%s", out)
	}
}

func TestDevicePairSaysWhenNoDirectListenerCanBeAnnounced(t *testing.T) {
	out := pairWithAnnouncer(t, fakeAnnouncer{err: errAnnounceNoDirect})
	if !strings.Contains(out, "not announced on the local network") {
		t.Fatalf("device pair did not say the daemon is not announced:\n%s", out)
	}
}

func TestDevicePairReportsAFailedAnnouncementWithoutFailingThePairing(t *testing.T) {
	out := pairWithAnnouncer(t, fakeAnnouncer{err: errAnnounceStart})
	if pairingCodePattern.FindString(out) == "" {
		t.Fatalf("a failed announcement must not stop the pairing code:\n%s", out)
	}
	if !strings.Contains(out, "could not start") {
		t.Fatalf("device pair did not report the failed announcement:\n%s", out)
	}
}
