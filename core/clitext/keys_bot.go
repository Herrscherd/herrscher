package clitext

// Keys of the bot family, which sets how an agent answers on one gateway.
const (
	ParamGateway = "Gateway"

	HostBotSet           = "cli.host.bot.set"
	HostBotShow          = "cli.host.bot.show"
	HostBotShowPartial   = "cli.host.bot.show_partial"
	HostBotStateActive   = "cli.host.bot.state_active"
	HostBotStatePaused   = "cli.host.bot.state_paused"
	HostErrBotValue      = "cli.host.err.bot_value"
	HostErrBotWhole      = "cli.host.err.bot_whole"
	HostErrBotAmount     = "cli.host.err.bot_amount"
	HostErrBotGateway    = "cli.host.err.bot_gateway"
	HostErrBotNothing    = "cli.host.err.bot_nothing"
	CmdParamBotName      = "cli.help.param.bot.set.name"
	CmdParamBotGateway   = "cli.help.param.bot.set.gateway"
	CmdParamBotActive    = "cli.help.param.bot.set.active"
	CmdParamBotAnswersTo = "cli.help.param.bot.set.answers_to"
	CmdParamBotHourly    = "cli.help.param.bot.set.hourly"
	CmdParamBotPerMinute = "cli.help.param.bot.set.per_minute"
	CmdParamBotDaily     = "cli.help.param.bot.set.daily"
)

func botKeys() map[Key][]string {
	return map[Key][]string{
		HostBotSet:           {ParamName, ParamGateway},
		HostBotShow:          {ParamName, ParamGateway, ParamState},
		HostBotShowPartial:   {ParamName, ParamGateway, ParamState},
		HostBotStateActive:   nil,
		HostBotStatePaused:   nil,
		HostErrBotValue:      {ParamField, ParamValue, ParamChoices},
		HostErrBotWhole:      {ParamField, ParamValue},
		HostErrBotAmount:     {ParamField, ParamValue},
		HostErrBotGateway:    {ParamGateway, ParamChoices},
		HostErrBotNothing:    nil,
		CmdParamBotName:      nil,
		CmdParamBotGateway:   nil,
		CmdParamBotActive:    {ParamChoices},
		CmdParamBotAnswersTo: {ParamChoices},
		CmdParamBotHourly:    nil,
		CmdParamBotPerMinute: nil,
		CmdParamBotDaily:     nil,
	}
}
