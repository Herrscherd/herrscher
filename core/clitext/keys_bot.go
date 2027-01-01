package clitext

// Keys of the bot family, which sets how an agent answers on one gateway.
const (
	ParamGateway = "Gateway"

	HostBotSet                 = "cli.host.bot.set"
	HostBotShow                = "cli.host.bot.show"
	HostBotShowPartial         = "cli.host.bot.show_partial"
	HostBotStateActive         = "cli.host.bot.state_active"
	HostBotStatePaused         = "cli.host.bot.state_paused"
	HostBotRolesMember         = "cli.host.bot.roles_member"
	HostBotRolesViewer         = "cli.host.bot.roles_viewer"
	HostBotApproverOwner       = "cli.host.bot.approver_owner"
	HostBotApproverOperator    = "cli.host.bot.approver_operator"
	HostBotImageNotFollowed    = "cli.host.bot.image_not_followed"
	HostBotNameNotFollowed     = "cli.host.bot.name_not_followed"
	HostBotPresenceNotApplied  = "cli.host.bot.presence_not_applied"
	HostBotPlace               = "cli.host.bot.place"
	HostBotPlaceAlready        = "cli.host.bot.place_already"
	HostBotDuoSet              = "cli.host.bot.duo_set"
	HostBotDuoLine             = "cli.host.bot.duo_line"
	HostBotDuoReviewer         = "cli.host.bot.duo_reviewer"
	HostBotDuoNoReviewer       = "cli.host.bot.duo_no_reviewer"
	HostBotDuoRequest          = "cli.host.bot.duo_request"
	HostBotDuoPullRequest      = "cli.host.bot.duo_pull_request"
	HostBotDuoTurn             = "cli.host.bot.duo_turn"
	HostErrBotValue            = "cli.host.err.bot_value"
	HostErrBotWhole            = "cli.host.err.bot_whole"
	HostErrBotLine             = "cli.host.err.bot_line"
	HostErrBotAmount           = "cli.host.err.bot_amount"
	HostErrBotGateway          = "cli.host.err.bot_gateway"
	HostErrBotNothing          = "cli.host.err.bot_nothing"
	HostErrBotNoOwnBot         = "cli.host.err.bot_no_own_bot"
	HostErrBotNoDesk           = "cli.host.err.bot_no_desk"
	HostErrBotRefused          = "cli.host.err.bot_refused"
	HostErrBotPlatform         = "cli.host.err.bot_platform"
	HostErrBotNoPresenceValues = "cli.host.err.bot_no_presence_values"
	HostErrBotNoImage          = "cli.host.err.bot_no_image"
	HostErrBotImageRead        = "cli.host.err.bot_image_read"
	HostErrBotSessionActivity  = "cli.host.err.bot_session_activity"
	HostErrBotNameNickname     = "cli.host.err.bot_name_nickname"
	HostBotTokenPrompt         = "cli.host.bot.token_prompt"
	HostBotTokenKept           = "cli.host.bot.token_kept"
	HostErrBotTokenShared      = "cli.host.err.bot_token_shared"
	HostErrBotTokenNoTerminal  = "cli.host.err.bot_token_no_terminal"
	HostErrBotTokenInvalid     = "cli.host.err.bot_token_invalid"
	HostErrBotTokenOperands    = "cli.host.err.bot_token_operands"
	HostErrBotTokenTerminal    = "cli.host.err.bot_token_terminal"
	HostErrBotPlaceMissing     = "cli.host.err.bot_place_missing"
	HostErrBotPlaceNoDesk      = "cli.host.err.bot_place_no_desk"
	HostErrBotPlaceUnknown     = "cli.host.err.bot_place_unknown"
	HostErrBotPlaceAmbiguous   = "cli.host.err.bot_place_ambiguous"
	HostErrBotPlaceUnreachable = "cli.host.err.bot_place_unreachable"
	HostErrBotPlaceNever       = "cli.host.err.bot_place_never"
	CmdParamBotName            = "cli.help.param.bot.set.name"
	CmdParamBotGateway         = "cli.help.param.bot.set.gateway"
	CmdParamBotActive          = "cli.help.param.bot.set.active"
	CmdParamBotAnswersTo       = "cli.help.param.bot.set.answers_to"
	CmdParamBotHourly          = "cli.help.param.bot.set.hourly"
	CmdParamBotPerMinute       = "cli.help.param.bot.set.per_minute"
	CmdParamBotDaily           = "cli.help.param.bot.set.daily"
	CmdParamBotAbout           = "cli.help.param.bot.set.about"
	CmdParamBotNickname        = "cli.help.param.bot.set.nickname"
	CmdParamBotBanner          = "cli.help.param.bot.set.banner"
	CmdParamBotInheritImage    = "cli.help.param.bot.set.inherit_image"
	CmdParamBotInheritName     = "cli.help.param.bot.set.inherit_name"
	CmdParamBotStatus          = "cli.help.param.bot.set.status"
	CmdParamBotActivity        = "cli.help.param.bot.set.activity"
	CmdParamBotActivityText    = "cli.help.param.bot.set.activity_text"
	CmdParamBotShowSession     = "cli.help.param.bot.set.show_session"
	CmdParamBotUnknown         = "cli.help.param.bot.set.unknown"
	CmdParamBotPlace           = "cli.help.param.bot.place.place"
	CmdParamBotDuoWhen         = "cli.help.param.bot.duo.when"
)

func botKeys() map[Key][]string {
	return map[Key][]string{
		HostBotSet:                 {ParamName, ParamGateway},
		HostBotShow:                {ParamName, ParamGateway, ParamState},
		HostBotShowPartial:         {ParamName, ParamGateway, ParamState},
		HostBotStateActive:         nil,
		HostBotStatePaused:         nil,
		HostBotRolesMember:         nil,
		HostBotRolesViewer:         nil,
		HostBotApproverOwner:       nil,
		HostBotApproverOperator:    nil,
		HostBotImageNotFollowed:    {ParamGateway},
		HostBotNameNotFollowed:     {ParamGateway},
		HostBotPresenceNotApplied:  {ParamGateway},
		HostBotPlace:               {ParamName, ParamChannels},
		HostBotPlaceAlready:        {ParamName, ParamChannel},
		HostBotDuoSet:              {ParamState},
		HostBotDuoLine:             {ParamState},
		HostBotDuoReviewer:         {ParamName},
		HostBotDuoNoReviewer:       nil,
		HostBotDuoRequest:          nil,
		HostBotDuoPullRequest:      nil,
		HostBotDuoTurn:             nil,
		CmdParamBotDuoWhen:         nil,
		HostErrBotValue:            {ParamField, ParamValue, ParamChoices},
		HostErrBotWhole:            {ParamField, ParamValue},
		HostErrBotLine:             {ParamField, ParamMax},
		HostErrBotAmount:           {ParamField, ParamValue},
		HostErrBotGateway:          {ParamGateway, ParamChoices},
		HostErrBotNothing:          nil,
		HostErrBotNoOwnBot:         {ParamName, ParamGateway},
		HostErrBotNoDesk:           {ParamGateway},
		HostErrBotRefused:          {ParamGateway},
		HostErrBotPlatform:         {ParamGateway},
		HostErrBotNoPresenceValues: {ParamGateway},
		HostErrBotNoImage:          nil,
		HostErrBotImageRead:        nil,
		HostErrBotSessionActivity:  nil,
		HostErrBotNameNickname:     nil,
		HostBotTokenPrompt:         {ParamName, ParamGateway},
		HostBotTokenKept:           {ParamName, ParamGateway, ParamKey},
		HostErrBotTokenShared:      {ParamKey, ParamChoices},
		HostErrBotTokenNoTerminal:  nil,
		HostErrBotTokenInvalid:     nil,
		HostErrBotTokenOperands:    nil,
		HostErrBotTokenTerminal:    nil,
		HostErrBotPlaceMissing:     nil,
		HostErrBotPlaceNoDesk:      {ParamGateway},
		HostErrBotPlaceUnknown:     {ParamChannel, ParamGateway},
		HostErrBotPlaceAmbiguous:   {ParamChannel},
		HostErrBotPlaceUnreachable: {ParamGateway},
		HostErrBotPlaceNever:       {ParamName},
		CmdParamBotName:            nil,
		CmdParamBotGateway:         nil,
		CmdParamBotActive:          {ParamChoices},
		CmdParamBotAnswersTo:       {ParamChoices},
		CmdParamBotHourly:          nil,
		CmdParamBotPerMinute:       nil,
		CmdParamBotDaily:           nil,
		CmdParamBotAbout:           nil,
		CmdParamBotNickname:        nil,
		CmdParamBotBanner:          nil,
		CmdParamBotInheritImage:    {ParamChoices},
		CmdParamBotInheritName:     {ParamChoices},
		CmdParamBotStatus:          nil,
		CmdParamBotActivity:        nil,
		CmdParamBotActivityText:    nil,
		CmdParamBotShowSession:     {ParamChoices},
		CmdParamBotUnknown:         {ParamChoices},
		CmdParamBotPlace:           nil,
	}
}
