package devicelink

import (
	"cmp"
	"slices"

	"github.com/Herrscherd/herrscher/core/internal/devices"
)

// RouteKind names one way a device may reach the daemon.
type RouteKind string

// RouteDirect, RouteTailscale and RouteSSH are the routes that the daemon serves.
const (
	RouteDirect    RouteKind = "direct"
	RouteTailscale RouteKind = "tailscale"
	RouteSSH       RouteKind = "ssh"
)

const (
	directPreference = iota + 1
	tailscalePreference
	sshPreference
)

func (k RouteKind) preference() int {
	switch k {
	case RouteDirect:
		return directPreference
	case RouteTailscale:
		return tailscalePreference
	case RouteSSH:
		return sshPreference
	}
	return 0
}

// Route is one way to reach the daemon, with the addresses it answers on. The lowest preference is the best.
type Route struct {
	Kind       RouteKind `json:"kind"`
	Preference int       `json:"preference"`
	Addresses  []string  `json:"addresses,omitempty"`
}

// Routes is every way to reach the daemon, with the fingerprint of the authority its listeners present.
type Routes struct {
	Authority string  `json:"authority,omitempty"`
	Routes    []Route `json:"routes"`
}

func newRoute(kind RouteKind, addresses []string) Route {
	return Route{Kind: kind, Preference: kind.preference(), Addresses: addresses}
}

func routesOf(authority *devices.Authority, doors []door) Routes {
	var served Routes
	for _, opened := range doors {
		served.Routes = append(served.Routes, newRoute(opened.kind, boundAddresses(opened.socket)))
	}
	if sshRouteServed {
		served.Routes = append(served.Routes, newRoute(RouteSSH, nil))
	}
	slices.SortStableFunc(served.Routes, func(a, b Route) int {
		return cmp.Compare(a.Preference, b.Preference)
	})
	if len(doors) > 0 {
		served.Authority = devices.KeyFingerprint(authority.AuthorityCertificate().RawSubjectPublicKeyInfo)
	}
	return served
}

const tailscaleNetwork = "Tailscale"

// Network names the network a route crosses, empty for a direct listener on the local network.
func (r Route) Network() string {
	if r.Kind == RouteTailscale {
		return tailscaleNetwork
	}
	return ""
}
