package devicelink

import (
	"crypto/x509/pkix"
	"net"
	"slices"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/devices"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/tailscale/tailscaletest"
)

func routeKindsOf(routes []Route) []RouteKind {
	kinds := make([]RouteKind, 0, len(routes))
	for _, route := range routes {
		kinds = append(kinds, route.Kind)
	}
	return kinds
}

func routeOf(t *testing.T, routes Routes, kind RouteKind) Route {
	t.Helper()
	for _, route := range routes.Routes {
		if route.Kind == kind {
			return route
		}
	}
	t.Fatalf("no %s route in %+v", kind, routes.Routes)
	return Route{}
}

func TestWithoutAnyListenerOnlyTheSSHRouteIsServedOnUnix(t *testing.T) {
	announced := routesOf(nil, nil)
	if !sshRouteServed {
		if len(announced.Routes) != 0 {
			t.Fatalf("no route should be announced on this platform: %+v", announced.Routes)
		}
		return
	}
	if !slices.Equal(routeKindsOf(announced.Routes), []RouteKind{RouteSSH}) {
		t.Fatalf("routes = %+v, want the ssh route alone", announced.Routes)
	}
	if got := announced.Routes[0].Addresses; len(got) != 0 {
		t.Fatalf("the ssh route carries no address, got %v", got)
	}
}

func TestADirectListenerIsAnnouncedWithItsBoundAddress(t *testing.T) {
	rig := newDeviceRig(t, time.Now)
	announced := rig.listener.served
	direct := routeOf(t, announced, RouteDirect)
	if !slices.Equal(direct.Addresses, []string{rig.addr}) {
		t.Fatalf("direct addresses = %v, want the bound %s", direct.Addresses, rig.addr)
	}
	if direct.Preference != 1 {
		t.Fatalf("direct preference = %d, want 1", direct.Preference)
	}
	want := devices.KeyFingerprint(rig.authority.AuthorityCertificate().RawSubjectPublicKeyInfo)
	if announced.Authority != want {
		t.Fatalf("authority = %q, want the SHA-256 of the authority key %q", announced.Authority, want)
	}
}

func TestATailnetListenerIsAnnouncedWithItsBoundAddresses(t *testing.T) {
	fake := tailscaletest.NewDaemon()
	rig := newTailnetRig(t, fake.Client(t))
	announced := rig.listener.served
	tailnet := routeOf(t, announced, RouteTailscale)
	if len(tailnet.Addresses) != len(tailnetTestAddresses().IPs) {
		t.Fatalf("tailnet addresses = %v, want one per tailnet IP", tailnet.Addresses)
	}
	for _, address := range tailnet.Addresses {
		if _, _, err := net.SplitHostPort(address); err != nil {
			t.Fatalf("tailnet address %q is not host:port: %v", address, err)
		}
	}
	if tailnet.Preference != 2 {
		t.Fatalf("tailscale preference = %d, want 2", tailnet.Preference)
	}
}

func TestEveryRouteIsAnnouncedInPreferenceOrder(t *testing.T) {
	announced := newDeviceFixture(t, time.Now).openBothRoutes(tailscaletest.NewDaemon().Client(t)).Routes()
	want := []RouteKind{RouteDirect, RouteTailscale}
	if sshRouteServed {
		want = append(want, RouteSSH)
	}
	if !slices.Equal(routeKindsOf(announced.Routes), want) {
		t.Fatalf("kinds = %v, want %v", routeKindsOf(announced.Routes), want)
	}
}

func TestATailnetRouteThatCannotBindRefusesTheStart(t *testing.T) {
	busy, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer obs.CloseRead(busy)
	address, isTCP := busy.Addr().(*net.TCPAddr)
	if !isTCP {
		t.Fatal("a TCP listener must have a TCP address")
	}
	settings := Settings{Listen: "127.0.0.1:0", TailnetPort: address.Port}
	if doors, err := newDeviceFixture(t, time.Now).open(t.Context(), settings, tailscaletest.NewDaemon().Client(t)); err == nil {
		t.Fatalf("a tailnet route on a busy port must refuse the start, got %+v", doors.Routes())
	}
}

func TestTheIssuedPairingReplyCarriesTheServedRoutes(t *testing.T) {
	rig := newDeviceRig(t, time.Now)
	announced := rig.listener.served
	reply := pairingReplyOf(t, rig)
	if reply.Status != statusIssued {
		t.Fatalf("status = %q, want issued", reply.Status)
	}
	if len(reply.Routes) != len(announced.Routes) {
		t.Fatalf("reply routes = %+v, want %+v", reply.Routes, announced.Routes)
	}
	if !slices.Equal(routeKindsOf(reply.Routes), routeKindsOf(announced.Routes)) {
		t.Fatalf("reply kinds = %v, want %v", routeKindsOf(reply.Routes), routeKindsOf(announced.Routes))
	}
}

func pairingReplyOf(t *testing.T, rig deviceRig) deviceReply {
	t.Helper()
	code := rig.openWindow()
	csr := signedRequest(t, newDeviceKey(t), pkix.Name{CommonName: "herrscher device"}, nil)
	done := make(chan deviceReply, 1)
	failed := make(chan error, 1)
	go func() {
		reply, err := exchangePairing(t.Context(), rig.addr, "127.0.0.1", rig.pin(), deviceHello{Code: code.String(), CSR: csr})
		if err != nil {
			failed <- err
			return
		}
		done <- reply
	}()
	rig.approve(code)
	select {
	case reply := <-done:
		return reply
	case err := <-failed:
		t.Fatal(err)
	case <-time.After(deviceTestTimeout):
		t.Fatal("the pairing reply did not arrive after the approval")
	}
	return deviceReply{}
}

func TestAListenerBoundToEveryAddressIsAnnouncedByItsPortAlone(t *testing.T) {
	for bound, want := range map[string]string{
		"0.0.0.0:7443":   ":7443",
		"[::]:7443":      ":7443",
		"127.0.0.1:7443": "127.0.0.1:7443",
		"[::1]:7443":     "[::1]:7443",
		"host.lan:7443":  "host.lan:7443",
	} {
		if got := announcedAddress(bound); got != want {
			t.Errorf("announcedAddress(%q) = %q, want %q", bound, got, want)
		}
	}
}
