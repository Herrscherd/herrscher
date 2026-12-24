package devicescmd

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"errors"
	"log/slog"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/devices"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

var pairingCodePattern = regexp.MustCompile(`[ABCDEFGHJKLMNPQRSTUVWXYZ23456789]{5}-[ABCDEFGHJKLMNPQRSTUVWXYZ23456789]{5}`)

func listeningDevices() (bool, error) { return true, nil }

func deviceRegistry(t *testing.T) (*cli.Registry, *state.State) {
	t.Helper()
	return deviceRegistryWith(t, Needs{})
}

func deviceRegistryWith(t *testing.T, needs Needs) (*cli.Registry, *state.State) {
	t.Helper()
	st, err := state.LoadState(t.TempDir() + "/state.json")
	if err != nil {
		t.Fatal(err)
	}
	needs.Messages = clitext.NewMessages()
	needs.Desk = devices.NewDesk(st, time.Now)
	needs.Assignments = func() (map[string]authz.Holder, error) { return authz.ParseAssignments(st.RoleNames()) }
	if needs.Lang == nil {
		needs.Lang = func() i18n.Language { return i18n.English }
	}
	if needs.Listening == nil {
		needs.Listening = listeningDevices
	}
	family, err := Family(needs)
	if err != nil {
		t.Fatal(err)
	}
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := reg.MountNative(family); err != nil {
		t.Fatal(err)
	}
	return reg, st
}

func TestDevicePairWarnsWhenNoDeviceListenerIsConfigured(t *testing.T) {
	reg, _ := deviceRegistryWith(t, Needs{Listening: func() (bool, error) { return false, nil }})
	out, err := dispatchDevice(t, reg, "device", "pair", "--role", "viewer")
	if err != nil {
		t.Fatalf("device pair: %v", err)
	}
	if pairingCodePattern.FindString(out) == "" {
		t.Fatalf("device pair without a listener refused the window instead of warning:\n%s", out)
	}
	if !strings.Contains(out, "deviceListen") {
		t.Fatalf("device pair without a listener did not warn about deviceListen:\n%s", out)
	}
}

func TestDevicePairDoesNotWarnWhenADeviceListenerIsConfigured(t *testing.T) {
	reg, _ := deviceRegistryWith(t, Needs{Listening: func() (bool, error) { return true, nil }})
	out, err := dispatchDevice(t, reg, "device", "pair", "--role", "viewer")
	if err != nil {
		t.Fatalf("device pair: %v", err)
	}
	if strings.Contains(out, "deviceListen") {
		t.Fatalf("device pair warned about deviceListen although one is configured:\n%s", out)
	}
}

func dispatchDevice(t *testing.T, reg *cli.Registry, args ...string) (string, error) {
	t.Helper()
	res, err := reg.Dispatch(t.Context(), args)
	return cli.Render(clitext.NewMessages(), res, err, reg.WantsJSON(args), i18n.English)
}

func pairCode(t *testing.T, reg *cli.Registry, args ...string) string {
	t.Helper()
	out, err := dispatchDevice(t, reg, append([]string{"device", "pair"}, args...)...)
	if err != nil {
		t.Fatalf("device pair: %v", err)
	}
	code := pairingCodePattern.FindString(out)
	if code == "" {
		t.Fatalf("device pair printed no code: %q", out)
	}
	return code
}

func redeemWith(t *testing.T, st *state.State, code string) string {
	t.Helper()
	parsed, err := devices.ParsePairingCode(code)
	if err != nil {
		t.Fatal(err)
	}
	csr := phoneRequest(t)
	if err := st.UpdateDevices(time.Now(), func(registry *devices.Registry) error {
		return registry.Redeem(time.Now(), parsed, csr.Raw)
	}); err != nil {
		t.Fatalf("redeem: %v", err)
	}
	return devices.ShortFingerprint(csr.RawSubjectPublicKeyInfo)
}

func phoneRequest(t *testing.T) *x509.CertificateRequest {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{Subject: pkix.Name{CommonName: "phone"}}, key)
	if err != nil {
		t.Fatal(err)
	}
	csr, err := x509.ParseCertificateRequest(der)
	if err != nil {
		t.Fatal(err)
	}
	return csr
}

func wrongCodeLike(code string) string {
	if strings.HasPrefix(code, "A") {
		return "B" + code[1:]
	}
	return "A" + code[1:]
}

func wrongFingerprintLike(fingerprint string) string {
	if strings.HasPrefix(fingerprint, "A") {
		return "B" + fingerprint[1:]
	}
	return "A" + fingerprint[1:]
}

func TestPairPrintsACodeThatGrantsViewerByDefault(t *testing.T) {
	reg, _ := deviceRegistry(t)
	out, err := dispatchDevice(t, reg, "device", "pair")
	if err != nil {
		t.Fatal(err)
	}
	if pairingCodePattern.FindString(out) == "" {
		t.Fatalf("pair printed no code: %q", out)
	}
	if !strings.Contains(out, "viewer") {
		t.Fatalf("pair must say the default role is viewer: %q", out)
	}
}

func TestASecondPairingWindowIsRefused(t *testing.T) {
	reg, _ := deviceRegistry(t)
	pairCode(t, reg, "device", "pair")
	if _, err := dispatchDevice(t, reg, "device", "pair"); !errors.Is(err, devices.ErrPairingOpen) {
		t.Fatalf("second window = %v, want ErrPairingOpen", err)
	}
}

func TestPairRefusesARoleThatIsNotGrantableWithItsReason(t *testing.T) {
	cases := []struct {
		name string
		lang i18n.Language
		want string
	}{
		{"English", i18n.English, `a device can only be given a role herrscher grants: unknown role: "archduke"`},
		{"French", i18n.French, `un appareil ne peut recevoir qu'un rôle que herrscher accorde : rôle inconnu : "archduke"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reg, _ := deviceRegistryWith(t, Needs{Lang: func() i18n.Language { return tc.lang }})
			_, err := dispatchDevice(t, reg, "device", "pair", "--role", "archduke")
			if !errors.Is(err, authz.ErrUnknownRole) {
				t.Fatalf("pair --role archduke = %v, want errors.Is ErrUnknownRole", err)
			}
			if err.Error() != tc.want {
				t.Fatalf("pair --role archduke = %q, want %q", err.Error(), tc.want)
			}
		})
	}
}

func TestApproveWithoutAFingerprintOnlyShowsTheRequestAndSignsNothing(t *testing.T) {
	reg, st := deviceRegistry(t)
	code := pairCode(t, reg, "device", "pair", "--name", "telephone", "--role", "viewer")
	fingerprint := redeemWith(t, st, code)
	out, err := dispatchDevice(t, reg, "device", "approve", code)
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if !strings.Contains(out, fingerprint) || !strings.Contains(out, "telephone") {
		t.Fatalf("the preview must show the name and the fingerprint the device shows: %q", out)
	}
	if len(st.DeviceRegistry().Devices) != 0 {
		t.Fatal("a preview must not sign a device")
	}
	if st.DeviceRegistry().Pairing == nil || st.DeviceRegistry().Pairing.Pending == nil {
		t.Fatal("a preview must leave the request waiting")
	}
}

func TestAWrongFingerprintSignsNothingAndCountsAsAnAttempt(t *testing.T) {
	reg, st := deviceRegistry(t)
	code := pairCode(t, reg, "device", "pair")
	fingerprint := redeemWith(t, st, code)
	_, err := dispatchDevice(t, reg, "device", "approve", code, "--fingerprint", wrongFingerprintLike(fingerprint))
	if !errors.Is(err, devices.ErrFingerprintMismatch) {
		t.Fatalf("wrong fingerprint = %v, want ErrFingerprintMismatch", err)
	}
	if len(st.DeviceRegistry().Devices) != 0 {
		t.Fatal("a wrong fingerprint must not register a device")
	}
	if st.DeviceRegistry().Pairing.Failures != 1 {
		t.Fatal("a wrong fingerprint must be saved as one attempt")
	}
}

func TestTheFullPairingGrantsTheRoleAndShowsTheDevice(t *testing.T) {
	reg, st := deviceRegistry(t)
	code := pairCode(t, reg, "device", "pair", "--name", "telephone", "--role", "viewer")
	fingerprint := redeemWith(t, st, code)

	out, err := dispatchDevice(t, reg, "device", "approve", code, "--fingerprint", fingerprint)
	if err != nil {
		t.Fatalf("device approve: %v", err)
	}
	if !strings.Contains(out, "viewer") || !strings.Contains(out, "telephone") {
		t.Fatalf("approve must name the device and its role: %q", out)
	}
	registry := st.DeviceRegistry()
	if len(registry.Devices) != 1 {
		t.Fatalf("approve registered %d devices, want 1", len(registry.Devices))
	}
	device := registry.Devices[0]
	if got := st.RoleNames()[device.ID.Principal().ID]; got != "viewer" {
		t.Fatalf("the device holds %q, want viewer", got)
	}

	list, err := dispatchDevice(t, reg, "device", "list")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(list, device.ID.String()) || !strings.Contains(list, "active") {
		t.Fatalf("list must show the device as active: %q", list)
	}

	if _, err = dispatchDevice(t, reg, "device", "revoke", device.ID.String()); err != nil {
		t.Fatalf("device revoke: %v", err)
	}
	list, err = dispatchDevice(t, reg, "device", "list", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var listing struct {
		Devices []struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"devices"`
	}
	if unmarshalErr := json.Unmarshal([]byte(list), &listing); unmarshalErr != nil {
		t.Fatalf("list --json is not JSON: %v: %q", unmarshalErr, list)
	}
	if len(listing.Devices) != 1 || listing.Devices[0].Status != "revoked" {
		t.Fatalf("after revoke the list says %q", list)
	}
}

func TestTheFirstDeviceGrantWarnsAboutTheCliffAndTheApprovingAccount(t *testing.T) {
	reg, st := deviceRegistry(t)
	code := pairCode(t, reg, "device", "pair")
	fingerprint := redeemWith(t, st, code)
	out, err := dispatchDevice(t, reg, "device", "approve", code, "--fingerprint", fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "viewer") || !strings.Contains(out, "approved this device") {
		t.Fatalf("the first grant must warn that gateways without a role and the approving account lose their rights: %q", out)
	}
}

func TestApproveRefusesAWrongCodeAndCountsIt(t *testing.T) {
	reg, st := deviceRegistry(t)
	code := pairCode(t, reg, "device", "pair")
	redeemWith(t, st, code)
	if _, err := dispatchDevice(t, reg, "device", "approve", wrongCodeLike(code)); !errors.Is(err, devices.ErrWrongCode) {
		t.Fatalf("wrong code = %v, want ErrWrongCode", err)
	}
	if st.DeviceRegistry().Pairing.Failures != 1 {
		t.Fatal("a refused code must be counted in the saved window")
	}
}

func TestApproveOutputNeverRepeatsTheCode(t *testing.T) {
	reg, st := deviceRegistry(t)
	code := pairCode(t, reg, "device", "pair")
	fingerprint := redeemWith(t, st, code)
	out, err := dispatchDevice(t, reg, "device", "approve", code, "--fingerprint", fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, code) || strings.Contains(out, strings.ReplaceAll(code, "-", "")) {
		t.Fatalf("approve repeated the pairing code: %q", out)
	}
}

func TestNoLogLineCarriesThePairingCode(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })

	reg, st := deviceRegistry(t)
	code := pairCode(t, reg, "device", "pair")
	fingerprint := redeemWith(t, st, code)
	if _, err := dispatchDevice(t, reg, "device", "approve", code, "--fingerprint", fingerprint); err != nil {
		t.Fatal(err)
	}
	if logs.Len() == 0 {
		t.Fatal("the journal recorded nothing: pairing and approval must be logged")
	}
	if strings.Contains(logs.String(), code) {
		t.Fatalf("a log line carries the pairing code: %s", logs.String())
	}
}

func TestDenyClosesTheWindowAndNothingIsGranted(t *testing.T) {
	reg, st := deviceRegistry(t)
	code := pairCode(t, reg, "device", "pair")
	redeemWith(t, st, code)
	if _, err := dispatchDevice(t, reg, "device", "deny", code); err != nil {
		t.Fatalf("device deny: %v", err)
	}
	if _, err := dispatchDevice(t, reg, "device", "approve", code); !errors.Is(err, devices.ErrNoPairingWindow) {
		t.Fatalf("approve after deny = %v, want ErrNoPairingWindow", err)
	}
	if len(st.DeviceRegistry().Devices) != 0 {
		t.Fatal("deny must not register a device")
	}
}

func TestRevokeAndApproveNameWhatTheyNeed(t *testing.T) {
	reg, _ := deviceRegistry(t)
	if _, err := dispatchDevice(t, reg, "device", "revoke"); !errors.Is(err, errIDMissing) {
		t.Fatalf("revoke with no id = %v, want errIDMissing", err)
	}
	if _, err := dispatchDevice(t, reg, "device", "approve"); !errors.Is(err, errCodeMissing) {
		t.Fatalf("approve with no code = %v, want errCodeMissing", err)
	}
}
