package clitext

// Keys of the refusals of a route.
const (
	RouteNoRoleAgent = "cli.route.no_role_agent"
	RouteWrap        = "cli.route.wrap"
)

func daemonRouteKeys() map[Key][]string {
	return map[Key][]string{
		RouteNoRoleAgent: {ParamRole},
		RouteWrap:        nil,
	}
}
