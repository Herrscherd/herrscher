package clitext

// Keys of the session commit verb: its usage and its refusals.
const (
	CmdParamSessionCommitMessage = "cli.help.param.session.commit.message"
	CmdParamSessionCommitAll     = "cli.help.param.session.commit.all"

	SessionCommitEmpty     = "cli.session.commit.empty"
	SessionCommitTooLong   = "cli.session.commit.too_long"
	SessionCommitScope     = "cli.session.commit.scope"
	SessionCommitBadPath   = "cli.session.commit.bad_path"
	SessionCommitNothing   = "cli.session.commit.nothing"
	SessionCommitFailed    = "cli.session.commit.failed"
	SessionCommitForbidden = "cli.session.commit.forbidden"
)

func sessionCommitKeys() map[Key][]string {
	return map[Key][]string{
		CmdParamSessionCommitMessage: nil,
		CmdParamSessionCommitAll:     nil,

		SessionCommitEmpty:     {ParamName},
		SessionCommitTooLong:   {ParamName, ParamLimit},
		SessionCommitScope:     {ParamName},
		SessionCommitBadPath:   {ParamName},
		SessionCommitNothing:   {ParamName},
		SessionCommitFailed:    {ParamName},
		SessionCommitForbidden: {ParamName},
	}
}
