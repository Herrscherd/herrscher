package clitext

// Keys of the handoff messages.
const (
	HandoffAccountInherited = "cli.handoff.account_inherited"
	HandoffBriefFrom        = "cli.handoff.brief_from"
	HandoffNotDelivered     = "cli.handoff.not_delivered"
	HandoffWrap             = "cli.handoff.wrap"
)

func handoffKeys() map[Key][]string {
	return map[Key][]string{
		HandoffAccountInherited: {ParamVaultAccount, ParamCommand, ParamSource},
		HandoffBriefFrom:        {ParamSource},
		HandoffNotDelivered:     {ParamName},
		HandoffWrap:             nil,
	}
}
