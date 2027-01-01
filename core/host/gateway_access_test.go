package host

import (
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/devicelink"
	"github.com/Herrscherd/herrscher/core/internal/tailscale"
)

const testDirectListen = "127.0.0.1:0"

func accessFamily(t *testing.T, settings devicelink.Settings) gatewayFamily {
	t.Helper()
	family := gatewayFamilyFor(t, nil)
	plan, err := devicelink.Resolve(t.Context(), clitext.NewMessages(), settings, tailscale.Client{})
	if err != nil {
		t.Fatal(err)
	}
	family.access = devicelink.NewAccess(clitext.NewMessages(), plan, family.store, family.store, time.Now)
	t.Cleanup(family.access.Close)
	return family
}

func accessSwitch(value string) command.Input {
	return command.Input{Args: map[string]string{paramSetEnabled: value}}
}

func TestAccessIsAbsentFromTheListWithoutADoor(t *testing.T) {
	family := accessFamily(t, devicelink.Settings{})
	listing, err := family.listing(operatorContext())
	if err != nil {
		t.Fatal(err)
	}
	if listing.Access != nil {
		t.Fatalf("access = %+v with no door configured, want none", listing.Access)
	}
}

func TestAccessIsLeftOutOfTheListForAnyoneButTheOperator(t *testing.T) {
	family := accessFamily(t, devicelink.Settings{Listen: testDirectListen})
	if err := family.access.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	listing, err := family.listing(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if listing.Access != nil {
		t.Fatalf("access = %+v for a reader who is not the operator, want none", listing.Access)
	}
}

func TestAccessListsTheOpenDirectDoorWithItsAddress(t *testing.T) {
	family := accessFamily(t, devicelink.Settings{Listen: testDirectListen})
	if err := family.access.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	listing, err := family.listing(operatorContext())
	if err != nil {
		t.Fatal(err)
	}
	if listing.Access == nil || !listing.Access.Enabled {
		t.Fatalf("access = %+v, want it enabled", listing.Access)
	}
	if listing.Access.Network != "" || !strings.HasPrefix(listing.Access.Address, "127.0.0.1:") {
		t.Fatalf("access = %+v, want a direct door on 127.0.0.1", listing.Access)
	}
}

func TestAccessNamesTheTailnetAsItsNetwork(t *testing.T) {
	status := devicelink.Status{
		Configured: true,
		Enabled:    true,
		Routes: devicelink.Routes{Routes: []devicelink.Route{
			{Kind: devicelink.RouteTailscale, Preference: 2, Addresses: []string{"100.64.1.2:7443"}},
		}},
	}
	row := accessRowOf(status)
	if row == nil || row.Network != "Tailscale" || row.Address != "100.64.1.2:7443" {
		t.Fatalf("access = %+v, want the tailnet address on Tailscale", row)
	}
}

func TestAccessShowsTheConfiguredAddressWhileSwitchedOff(t *testing.T) {
	family := accessFamily(t, devicelink.Settings{Listen: testDirectListen})
	if err := family.accessRunSetting(t, "off"); err != nil {
		t.Fatal(err)
	}
	listing, err := family.listing(operatorContext())
	if err != nil {
		t.Fatal(err)
	}
	if listing.Access == nil || listing.Access.Enabled || listing.Access.Address != testDirectListen {
		t.Fatalf("access = %+v, want it off with the configured address", listing.Access)
	}
}

func TestTheTextListSaysWhetherDevicesReachTheDaemon(t *testing.T) {
	for _, tc := range []struct {
		name   string
		access *gatewayAccess
		want   string
	}{
		{name: "open", access: &gatewayAccess{Enabled: true, Address: "192.0.2.7:7443"}, want: "devices reach this daemon at 192.0.2.7:7443"},
		{name: "closed", access: &gatewayAccess{Address: "192.0.2.7:7443"}, want: "no device reaches this daemon"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			text, err := gatewayListing{Access: tc.access}.RenderText(clitext.NewMessages(), i18n.English)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(text, tc.want) {
				t.Fatalf("text = %q, want %q in it", text, tc.want)
			}
		})
	}
}

func TestAccessRefusesToTurnOnWithoutADoorAndStaysOff(t *testing.T) {
	family := accessFamily(t, devicelink.Settings{})
	if err := family.accessRunSetting(t, "off"); err != nil {
		t.Fatal(err)
	}
	if err := family.accessRunSetting(t, "on"); err == nil {
		t.Fatal("switching on without a configured door was accepted")
	}
	if family.store.DeviceAccessEnabled() {
		t.Fatal("the refused switch on was saved")
	}
}

func TestAccessRefusesAValueThatIsNotASwitch(t *testing.T) {
	family := accessFamily(t, devicelink.Settings{Listen: testDirectListen})
	if err := family.accessRunSetting(t, "maybe"); err == nil {
		t.Fatal("a value that is not a switch was accepted")
	}
}

func (f gatewayFamily) accessRunSetting(t *testing.T, value string) error {
	t.Helper()
	_, err := f.accessRun(operatorContext(), accessSwitch(value))
	return err
}
