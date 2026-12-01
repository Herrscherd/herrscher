package host

import (
	"context"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"net"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/devices"
	"github.com/Herrscherd/herrscher/core/internal/tailscale"
)

func routeKindsOf(routes []servedRoute) []routeKind {
	kinds := make([]routeKind, 0, len(routes))
	for _, route := range routes {
		kinds = append(kinds, route.Kind)
	}
	return kinds
}

func routeOf(t *testing.T, routes servedRoutes, kind routeKind) servedRoute {
	t.Helper()
	for _, route := range routes.Routes {
		if route.Kind == kind {
			return route
		}
	}
	t.Fatalf("no %s route in %+v", kind, routes.Routes)
	return servedRoute{}
}

func TestWithoutAnyListenerOnlyTheSSHRouteIsServedOnUnix(t *testing.T) {
	announced := announceRoutes(nil)
	if !sshRouteServed {
		if len(announced.Routes) != 0 {
			t.Fatalf("no route should be announced on this platform: %+v", announced.Routes)
		}
		return
	}
	if !slices.Equal(routeKindsOf(announced.Routes), []routeKind{routeSSH}) {
		t.Fatalf("routes = %+v, want the ssh route alone", announced.Routes)
	}
	if got := announced.Routes[0].Addresses; len(got) != 0 {
		t.Fatalf("the ssh route carries no address, got %v", got)
	}
}

func TestADirectListenerIsAnnouncedWithItsBoundAddress(t *testing.T) {
	rig := newDeviceRig(t, time.Now)
	announced := announceRoutes([]*deviceListener{rig.listener})
	direct := routeOf(t, announced, routeDirect)
	if !slices.Equal(direct.Addresses, []string{rig.addr}) {
		t.Fatalf("direct addresses = %v, want the bound %s", direct.Addresses, rig.addr)
	}
	if direct.Preference != 1 {
		t.Fatalf("direct preference = %d, want 1", direct.Preference)
	}
	want := devices.KeyFingerprint(rig.listener.authority.AuthorityCertificate().RawSubjectPublicKeyInfo)
	if announced.Authority != want {
		t.Fatalf("authority = %q, want the SHA-256 of the authority key %q", announced.Authority, want)
	}
}

func TestATailnetListenerIsAnnouncedWithItsBoundAddresses(t *testing.T) {
	fake := newFakeTailscaled()
	rig := newTailnetRig(t, fake.client(t))
	announced := announceRoutes([]*deviceListener{rig.listener})
	tailnet := routeOf(t, announced, routeTailscale)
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
	fixture := newDeviceFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	cfg := config.Config{DeviceListen: "127.0.0.1:0", DeviceTailscale: config.DeviceTailscale{Port: freeLocalPort(t)}}
	listeners, err := listenForDevices(ctx, newHostMessages(), cfg, fixture.st, newFakeTailscaled().client(t))
	if err != nil {
		t.Fatal(err)
	}
	announced := announceRoutes(listeners)
	want := []routeKind{routeDirect, routeTailscale}
	if sshRouteServed {
		want = append(want, routeSSH)
	}
	if !slices.Equal(routeKindsOf(announced.Routes), want) {
		t.Fatalf("kinds = %v, want %v", routeKindsOf(announced.Routes), want)
	}
}

func TestARouteThatDidNotStartIsNotAnnounced(t *testing.T) {
	fixture := newDeviceFixture(t)
	absent := tailscale.Client{Socket: filepath.Join(t.TempDir(), "absent.sock")}
	cfg := config.Config{DeviceTailscale: config.DeviceTailscale{Port: freeLocalPort(t)}}
	listeners, err := listenForDevices(t.Context(), newHostMessages(), cfg, fixture.st, absent)
	if err == nil {
		t.Fatalf("a tailnet route without tailscaled must not start, got listeners %v", listeners)
	}
	for _, route := range announceRoutes(listeners).Routes {
		if route.Kind == routeTailscale {
			t.Fatalf("a tailnet route that never started was announced: %+v", route)
		}
	}
}

func TestATailnetRouteThatCannotBindIsNotAnnounced(t *testing.T) {
	fixture := newDeviceFixture(t)
	port := freeLocalPort(t)
	var listenConfig net.ListenConfig
	busy, err := listenConfig.Listen(t.Context(), "tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { logCleanup(busy.Close()) })
	cfg := config.Config{DeviceTailscale: config.DeviceTailscale{Port: port}}
	listeners, err := listenForDevices(t.Context(), newHostMessages(), cfg, fixture.st, newFakeTailscaled().client(t))
	if err == nil {
		t.Fatalf("a tailnet route on a busy port must not start, got listeners %v", listeners)
	}
	for _, route := range announceRoutes(listeners).Routes {
		if route.Kind == routeTailscale {
			t.Fatalf("a tailnet route that failed to bind was announced: %+v", route)
		}
	}
}

func TestTheIssuedPairingReplyCarriesTheServedRoutes(t *testing.T) {
	rig := newDeviceRig(t, time.Now)
	announced := announceRoutes([]*deviceListener{rig.listener})
	rig.listener.announce(announced)
	reply := pairingReplyOf(t, rig, "observer")
	if reply.Status != deviceStatusIssued {
		t.Fatalf("status = %q, want issued", reply.Status)
	}
	if len(reply.Routes) != len(announced.Routes) {
		t.Fatalf("reply routes = %+v, want %+v", reply.Routes, announced.Routes)
	}
	if !slices.Equal(routeKindsOf(reply.Routes), routeKindsOf(announced.Routes)) {
		t.Fatalf("reply kinds = %v, want %v", routeKindsOf(reply.Routes), routeKindsOf(announced.Routes))
	}
}

func pairingReplyOf(t *testing.T, rig deviceRig, role string) deviceReply {
	t.Helper()
	code, parsed := rig.openWindow(role)
	key := newDeviceKey(t)
	csr, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{Subject: pkix.Name{CommonName: "herrscher device"}}, key)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan deviceReply, 1)
	failed := make(chan error, 1)
	go func() {
		reply, err := exchangePairing(t.Context(), rig.addr, "127.0.0.1", rig.pin(), deviceHello{Code: parsed.String(), CSR: csr})
		if err != nil {
			failed <- err
			return
		}
		done <- reply
	}()
	waitForDevice(t, func() bool {
		registry := rig.st.DeviceRegistry()
		return registry.Pairing != nil && registry.Pairing.Pending != nil
	})
	fingerprint := rig.st.DeviceRegistry().Pairing.Pending.Fingerprint
	if _, err := dispatchDevice(t, rig.reg, "device", "approve", code, "--fingerprint", fingerprint); err != nil {
		t.Fatalf("device approve: %v", err)
	}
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

func TestTheRoutesReplyHasOnlyTheRouteFields(t *testing.T) {
	announced := servedRoutes{
		Authority: strings.Repeat("ab", 32),
		Routes: []servedRoute{
			newServedRoute(routeDirect, []string{"192.0.2.10:7443"}),
			newServedRoute(routeTailscale, []string{"100.64.0.7:7443"}),
			newServedRoute(routeSSH, nil),
		},
	}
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
	announced := servedRoutes{
		Authority: strings.Repeat("cd", 32),
		Routes: []servedRoute{
			newServedRoute(routeDirect, []string{"192.0.2.10:7443"}),
			newServedRoute(routeSSH, nil),
		},
	}
	out, err := announced.render(clitext.NewMessages(), i18n.English, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"direct", "192.0.2.10:7443", "ssh", "herrscher proxy over ssh", announced.Authority} {
		if !strings.Contains(out, want) {
			t.Fatalf("text output misses %q:\n%s", want, out)
		}
	}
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
