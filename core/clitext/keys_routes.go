package clitext

// Names of the params the route replies share.
const (
	ParamPreference = "Preference"
	ParamPin        = "Pin"
)

// Keys of the route replies.
const (
	HostRouteNone      = "cli.host.route.none"
	HostRouteRow       = "cli.host.route.row"
	HostRouteProxy     = "cli.host.route.proxy"
	HostRouteAuthority = "cli.host.route.authority"
)

func routeKeys() map[Key][]string {
	return map[Key][]string{
		HostRouteNone:      nil,
		HostRouteRow:       {ParamPreference, ParamKind, ParamTarget},
		HostRouteProxy:     nil,
		HostRouteAuthority: {ParamPin},
	}
}
