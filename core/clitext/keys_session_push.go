package clitext

// Keys of the session push verb: its usage and its refusals.
const (
	SessionPushBase       = "cli.session.push.base"
	SessionPushForbidden  = "cli.session.push.forbidden"
	SessionPushNoOrigin   = "cli.session.push.no_origin"
	SessionPushRejected   = "cli.session.push.rejected"
	SessionPushRedirected = "cli.session.push.redirected"
	SessionPushFailed     = "cli.session.push.failed"

	SessionPushStaleOriginHead = "cli.session.push.stale_origin_head"
)

func sessionPushKeys() map[Key][]string {
	return map[Key][]string{
		SessionPushBase:       {ParamName},
		SessionPushForbidden:  {ParamName},
		SessionPushNoOrigin:   {ParamName},
		SessionPushRejected:   {ParamName},
		SessionPushRedirected: {ParamName},
		SessionPushFailed:     {ParamName},

		SessionPushStaleOriginHead: nil,
	}
}
