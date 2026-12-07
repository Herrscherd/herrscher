package oauthflow

import (
	"errors"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"syscall"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/tlspolicy"
)

// Dialing decides whether a call may connect to an address its name resolved to.
type Dialing func(netip.Addr) bool

var reservedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("2002::/16"),
}

// PublicAddress admits the addresses a provider can be published on: no loopback, private, link-local, shared or reserved address.
func PublicAddress(addr netip.Addr) bool {
	addr = addr.Unmap()
	if !addr.IsValid() || !addr.IsGlobalUnicast() || addr.IsPrivate() || addr.IsLoopback() || addr.IsLinkLocalUnicast() || addr.IsMulticast() || addr.IsUnspecified() {
		return false
	}
	return !slices.ContainsFunc(reservedPrefixes, func(prefix netip.Prefix) bool { return prefix.Contains(addr) })
}

// AnyAddress admits every address; it is the stand-in of a test server served on the loopback interface.
func AnyAddress(netip.Addr) bool {
	return true
}

// NewClient returns the client of the calls to a provider: its connections reach only the addresses dialing admits, its
// redirects stay on https, and it never goes through a proxy, so that the address checked is the one connected to.
func NewClient(timeout time.Duration, dialing Dialing) *http.Client {
	transport := tlspolicy.ThirdPartyTransport()
	transport.Proxy = nil
	dialer := &net.Dialer{Timeout: timeout, Control: controlOf(dialing)}
	transport.DialContext = dialer.DialContext
	return GuardRedirects(&http.Client{Timeout: timeout, Transport: transport})
}

// GuardRedirects returns a copy of client that refuses a redirect to any target but https.
func GuardRedirects(client *http.Client) *http.Client {
	guarded := *client
	guarded.CheckRedirect = requireHTTPS
	return &guarded
}

func requireHTTPS(request *http.Request, _ []*http.Request) error {
	if request.URL.Scheme != "https" {
		return ErrInsecureRedirect
	}
	return nil
}

func controlOf(dialing Dialing) func(network, address string, _ syscall.RawConn) error {
	return func(_, address string, _ syscall.RawConn) error {
		target, err := netip.ParseAddrPort(address)
		if err != nil {
			return errors.Join(ErrForbiddenAddress, err)
		}
		if !dialing(target.Addr()) {
			return ErrForbiddenAddress
		}
		return nil
	}
}
