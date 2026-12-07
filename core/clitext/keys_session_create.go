package clitext

// Notices of the session creation verb.
const (
	SessionCreateBaseIgnored = "cli.session.create.base_ignored"
)

func sessionCreateBaseKeys() map[Key][]string {
	return map[Key][]string{
		SessionCreateBaseIgnored: {ParamRef},
	}
}
