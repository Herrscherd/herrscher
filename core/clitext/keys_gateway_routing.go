package clitext

// Keys of the gateway defaults and of the notice routes.
const (
	CmdParamGatewayDefaultsSurfaces = "cli.help.param.gateway.defaults.surfaces"
	CmdParamGatewayDefaultsAsk      = "cli.help.param.gateway.defaults.ask"
	CmdParamNoticeRouteEvent        = "cli.help.param.notice.route.event"
	CmdParamNoticeRouteSurface      = "cli.help.param.notice.route.surface"
	CmdParamNoticeRouteValue        = "cli.help.param.notice.route.value"

	GatewayDefaultsLine = "cli.gateway.routing.defaults"
	GatewayListRow      = "cli.gateway.routing.row"
	GatewayNone         = "cli.gateway.routing.none"

	NoticeRouteRow  = "cli.notice.route.row"
	NoticeRouteNone = "cli.notice.route.none"

	HostFaultGatewayNothing = "cli.host.fault.gateway_nothing"
	HostFaultGatewayAsk     = "cli.host.fault.gateway_ask"
	HostFaultGatewayUnknown = "cli.host.fault.gateway_unknown"
	HostFaultNoticeEvent    = "cli.host.fault.notice_event"
	HostFaultNoticeValue    = "cli.host.fault.notice_value"
	HostFaultNoticeSurface  = "cli.host.fault.notice_surface"
	HostFaultNoticeApp      = "cli.host.fault.notice_app"

	ParamSurfaces = "Surfaces"
	ParamAsk      = "Ask"
	ParamDisplay  = "Display"
)

func gatewayRoutingKeys() map[Key][]string {
	return map[Key][]string{
		CmdParamGatewayDefaultsSurfaces: nil,
		CmdParamGatewayDefaultsAsk:      nil,
		CmdParamNoticeRouteEvent:        nil,
		CmdParamNoticeRouteSurface:      nil,
		CmdParamNoticeRouteValue:        nil,
		GatewayDefaultsLine:             {ParamSurfaces, ParamAsk},
		GatewayListRow:                  {ParamName, ParamDisplay},
		GatewayNone:                     nil,
		NoticeRouteRow:                  {ParamName, ParamSurfaces},
		NoticeRouteNone:                 nil,
		HostFaultGatewayNothing:         nil,
		HostFaultGatewayAsk:             {ParamValue, ParamAllowed},
		HostFaultGatewayUnknown:         {ParamValue, ParamAllowed},
		HostFaultNoticeEvent:            {ParamValue, ParamAllowed},
		HostFaultNoticeValue:            {ParamValue, ParamAllowed},
		HostFaultNoticeSurface:          {ParamValue, ParamAllowed},
		HostFaultNoticeApp:              {ParamValue},
	}
}
