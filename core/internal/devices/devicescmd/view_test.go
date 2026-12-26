package devicescmd

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/devicelink"
	"github.com/Herrscherd/herrscher/core/internal/devices"
)

const testDay = 24 * time.Hour

func pairedDevice() devices.Device {
	paired := time.Date(2026, time.March, 2, 8, 0, 0, 0, time.UTC)
	return devices.Device{Name: "phone", CreatedAt: paired, LastSeen: paired, CertExpiresAt: paired.Add(30 * testDay)}
}

func TestTheDeviceListShowsThePairingRoute(t *testing.T) {
	record := pairedDevice()
	record.Tailnet = &devices.TailnetNode{StableID: "nNodeA", Login: "shan@example.test"}
	listing := listingOf(&devices.Registry{Devices: []devices.Device{record}}, make(map[string]authz.Holder), record.LastSeen)
	if out := renderDeviceListing(clitext.NewMessages(), i18n.English, listing); !strings.Contains(out, "route: tailnet (node nNodeA, login shan@example.test)") {
		t.Fatalf("device list must show the tailnet route:\n%s", out)
	}
}

func TestTheDeviceListingShowsThePairingLimitAndMarksItWhenItNears(t *testing.T) {
	record := pairedDevice()
	assignments := make(map[string]authz.Holder)
	limit := record.LifetimeEndsAt()
	far := listingOf(&devices.Registry{Devices: []devices.Device{record}}, assignments, limit.Add(-100*testDay))
	if out := renderDeviceListing(clitext.NewMessages(), i18n.English, far); !strings.Contains(out, "pairing limit "+limit.Format(time.RFC3339)) {
		t.Fatalf("listing lacks the pairing limit:\n%s", out)
	}
	near := listingOf(&devices.Registry{Devices: []devices.Device{record}}, assignments, limit.Add(-testDay))
	if out := renderDeviceListing(clitext.NewMessages(), i18n.English, near); !strings.Contains(out, "pairing limit "+limit.Format(time.RFC3339)+", approaching") {
		t.Fatalf("listing does not mark the pairing limit as near:\n%s", out)
	}
}

func TestTheDeviceListingStatesEachCertificateStateInItsOwnSentence(t *testing.T) {
	record := pairedDevice()
	assignments := make(map[string]authz.Holder)
	expiry := record.CertExpiry().Format(time.RFC3339)
	cases := []struct {
		name string
		at   time.Time
		lang i18n.Language
		want string
	}{
		{"valid", record.CertExpiry().Add(-11 * testDay), i18n.English, "certificate valid until " + expiry},
		{"due", record.CertExpiry().Add(-testDay), i18n.English, "certificate due for renewal, expires " + expiry},
		{"expired", record.CertExpiry().Add(time.Hour), i18n.English, "certificate expired on " + expiry + ", a new pairing is required"},
		{"valid in French", record.CertExpiry().Add(-11 * testDay), i18n.French, "certificat valide jusqu'au " + expiry},
		{"due in French", record.CertExpiry().Add(-testDay), i18n.French, "certificat à renouveler, expire le " + expiry},
		{"expired in French", record.CertExpiry().Add(time.Hour), i18n.French, "certificat a expiré le " + expiry + ", un nouvel appairage est requis"},
	}
	for _, tc := range cases {
		listing := listingOf(&devices.Registry{Devices: []devices.Device{record}}, assignments, tc.at)
		out := renderDeviceListing(clitext.NewMessages(), tc.lang, listing)
		if !strings.Contains(out, tc.want) {
			t.Fatalf("%s: listing lacks %q:\n%s", tc.name, tc.want, out)
		}
	}
}

func TestTheRoutesReplyHasOnlyTheRouteFields(t *testing.T) {
	announced := routesView{Routes: devicelink.Routes{
		Authority: strings.Repeat("ab", 32),
		Routes: []devicelink.Route{
			{Kind: devicelink.RouteDirect, Preference: 1, Addresses: []string{"192.0.2.10:7443"}},
			{Kind: devicelink.RouteTailscale, Preference: 2, Addresses: []string{"100.64.0.7:7443"}},
			{Kind: devicelink.RouteSSH, Preference: 3},
		},
	}}
	body, err := json.Marshal(announced)
	if err != nil {
		t.Fatal(err)
	}
	allowedTop := []string{"authority", "routes"}
	allowedRoute := []string{"kind", "preference", "addresses"}
	var top struct {
		Routes []map[string]any `json:"routes"`
	}
	if err := json.Unmarshal(body, &top); err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(body, &fields); err != nil {
		t.Fatal(err)
	}
	for key := range fields {
		if !slices.Contains(allowedTop, key) {
			t.Fatalf("the routes reply leaks %q: %s", key, body)
		}
	}
	for _, route := range top.Routes {
		for key := range route {
			if !slices.Contains(allowedRoute, key) {
				t.Fatalf("a route leaks %q: %s", key, body)
			}
		}
	}
}

func TestTheRoutesTextNamesEachRouteAndTheAuthorityPin(t *testing.T) {
	announced := routesView{Routes: devicelink.Routes{
		Authority: strings.Repeat("cd", 32),
		Routes: []devicelink.Route{
			{Kind: devicelink.RouteDirect, Preference: 1, Addresses: []string{"192.0.2.10:7443"}},
			{Kind: devicelink.RouteSSH, Preference: 3},
		},
	}}
	out, err := announced.RenderText(clitext.NewMessages(), i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"direct", "192.0.2.10:7443", "ssh", "herrscher proxy over ssh", announced.Authority} {
		if !strings.Contains(out, want) {
			t.Fatalf("text output misses %q:\n%s", want, out)
		}
	}
}

func TestTheDeviceListCarriesThePairingLinkLifetime(t *testing.T) {
	listing := listingOf(&devices.Registry{}, make(map[string]authz.Holder), time.Now())
	wire, err := json.Marshal(listing)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		LinkSeconds int64 `json:"linkSeconds"`
	}
	if err := json.Unmarshal(wire, &got); err != nil {
		t.Fatal(err)
	}
	if want := int64(devices.PairingWindowLength / time.Second); got.LinkSeconds != want {
		t.Fatalf("linkSeconds = %d, want the pairing window %d", got.LinkSeconds, want)
	}
}
