package clitext

// Keys of the replies to a message addressed to a child session.
const (
	MentionAmbiguous = "cli.mention.ambiguous"
	MentionEmpty     = "cli.mention.empty"
	MentionRouted    = "cli.mention.routed"
)

func mentionKeys() map[Key][]string {
	return map[Key][]string{
		MentionAmbiguous: {ParamName, ParamSessions},
		MentionEmpty:     {ParamName},
		MentionRouted:    {ParamName},
	}
}
