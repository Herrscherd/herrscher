package clitext

// Keys of the gateway defaults and of the notice routes.
const (
	CmdParamGatewayDefaultsSurfaces = "cli.help.param.gateway.defaults.surfaces"
	CmdParamGatewayDefaultsAsk      = "cli.help.param.gateway.defaults.ask"
	CmdParamNoticeRouteEvent        = "cli.help.param.notice.route.event"
	CmdParamNoticeRouteSurface      = "cli.help.param.notice.route.surface"
	CmdParamNoticeRouteValue        = "cli.help.param.notice.route.value"
	CmdParamGatewayPlaceGateway     = "cli.help.param.gateway.place.gateway"
	CmdParamGatewayPlaceProject     = "cli.help.param.gateway.place.project"
	CmdParamGatewayPlaceMessages    = "cli.help.param.gateway.place.messages"
	CmdParamGatewayPlaceApprovals   = "cli.help.param.gateway.place.approvals"
	CmdParamGatewayPlaceTurns       = "cli.help.param.gateway.place.turns"
	CmdParamGatewaySetName          = "cli.help.param.gateway.set.name"
	CmdParamGatewaySetEnabled       = "cli.help.param.gateway.set.enabled"
	CmdParamGatewayAllowGateway     = "cli.help.param.gateway.allow.gateway"
	CmdParamGatewayAllowChat        = "cli.help.param.gateway.allow.chat"
	CmdParamGatewayAccessEnabled    = "cli.help.param.gateway.access.enabled"

	GatewayDefaultsLine = "cli.gateway.routing.defaults"
	GatewayListRow      = "cli.gateway.routing.row"
	GatewayInstallRow   = "cli.gateway.routing.installable"
	GatewayAccessOpen   = "cli.gateway.routing.access_open"
	GatewayAccessClosed = "cli.gateway.routing.access_closed"
	GatewayNone         = "cli.gateway.routing.none"

	NoticeRouteRow  = "cli.notice.route.row"
	NoticeRouteNone = "cli.notice.route.none"

	HostFaultGatewayNothing  = "cli.host.fault.gateway_nothing"
	HostFaultGatewayAsk      = "cli.host.fault.gateway_ask"
	HostFaultGatewayUnknown  = "cli.host.fault.gateway_unknown"
	HostFaultNoticeEvent     = "cli.host.fault.notice_event"
	HostFaultNoticeValue     = "cli.host.fault.notice_value"
	HostFaultNoticeSurface   = "cli.host.fault.notice_surface"
	HostFaultNoticeApp       = "cli.host.fault.notice_app"
	HostFaultPlaceNothing    = "cli.host.fault.place_nothing"
	HostFaultPlaceValue      = "cli.host.fault.place_value"
	HostFaultPlaceUnlinked   = "cli.host.fault.place_unlinked"
	HostFaultGatewaySetValue = "cli.host.fault.gateway_set_value"
	HostFaultGatewayNoChats  = "cli.host.fault.gateway_no_chats"
	HostFaultChatRefused     = "cli.host.fault.chat_refused"

	HostFaultGatewayAccessUnconfigured = "cli.host.fault.gateway_access_unconfigured"
	HostFaultGatewayAccessStopped      = "cli.host.fault.gateway_access_stopped"

	ParamSurfaces = "Surfaces"
	ParamAsk      = "Ask"
	ParamDisplay  = "Display"
	ParamChat     = "Chat"
)

func gatewayRoutingKeys() map[Key][]string {
	return map[Key][]string{
		CmdParamGatewayDefaultsSurfaces:    nil,
		CmdParamGatewayDefaultsAsk:         nil,
		CmdParamNoticeRouteEvent:           nil,
		CmdParamNoticeRouteSurface:         nil,
		CmdParamNoticeRouteValue:           nil,
		GatewayDefaultsLine:                {ParamSurfaces, ParamAsk},
		GatewayListRow:                     {ParamName, ParamDisplay},
		GatewayInstallRow:                  {ParamName, ParamModule},
		GatewayAccessOpen:                  {ParamAddress},
		GatewayAccessClosed:                nil,
		GatewayNone:                        nil,
		NoticeRouteRow:                     {ParamName, ParamSurfaces},
		NoticeRouteNone:                    nil,
		HostFaultGatewayNothing:            nil,
		HostFaultGatewayAsk:                {ParamValue, ParamAllowed},
		HostFaultGatewayUnknown:            {ParamValue, ParamAllowed},
		HostFaultNoticeEvent:               {ParamValue, ParamAllowed},
		HostFaultNoticeValue:               {ParamValue, ParamAllowed},
		HostFaultNoticeSurface:             {ParamValue, ParamAllowed},
		HostFaultNoticeApp:                 {ParamValue},
		CmdParamGatewayPlaceGateway:        nil,
		CmdParamGatewayPlaceProject:        nil,
		CmdParamGatewayPlaceMessages:       nil,
		CmdParamGatewayPlaceApprovals:      nil,
		CmdParamGatewayPlaceTurns:          nil,
		HostFaultPlaceNothing:              nil,
		HostFaultPlaceValue:                {ParamValue, ParamAllowed},
		HostFaultPlaceUnlinked:             {ParamGateway, ParamProject},
		CmdParamGatewaySetName:             nil,
		CmdParamGatewaySetEnabled:          nil,
		HostFaultGatewaySetValue:           {ParamValue, ParamAllowed},
		CmdParamGatewayAllowGateway:        nil,
		CmdParamGatewayAllowChat:           nil,
		CmdParamGatewayAccessEnabled:       nil,
		HostFaultGatewayAccessUnconfigured: nil,
		HostFaultGatewayAccessStopped:      nil,
		HostFaultGatewayNoChats:            {ParamGateway},
		HostFaultChatRefused:               {ParamChat},
	}
}
