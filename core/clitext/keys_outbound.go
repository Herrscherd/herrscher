package clitext

// Keys of the outcomes of an outbound message.
const (
	OutboundElsewhere = "cli.outbound.elsewhere"
	OutboundFailed    = "cli.outbound.failed"
	OutboundRefused   = "cli.outbound.refused"
	OutboundUnnamed   = "cli.outbound.unnamed"
	OutboundUnsent    = "cli.outbound.unsent"
)

func outboundKeys() map[Key][]string {
	return map[Key][]string{
		OutboundElsewhere: {ParamNames},
		OutboundFailed:    {ParamNames},
		OutboundRefused:   {ParamNames},
		OutboundUnnamed:   nil,
		OutboundUnsent:    {ParamNames},
	}
}
