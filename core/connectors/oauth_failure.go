package connectors

import (
	"slices"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

// SignInFailureKey returns the message of a browser sign in that failed, and whether err is such a failure. The message
// tells the operator the whole failure, so it is shown alone.
func SignInFailureKey(err error) (clitext.Key, bool) {
	for _, sentinel := range localized.Sentinels(err) {
		if slices.Contains(signInFailures(), sentinel.Key()) {
			return sentinel.Key(), true
		}
	}
	return "", false
}

func signInFailures() []clitext.Key {
	return []clitext.Key{
		clitext.HostFaultOAuthReconnect,
		clitext.HostFaultOAuthNoTokens,
		clitext.HostFaultOAuthLate,
		clitext.HostFaultOAuthRefused,
		clitext.HostFaultOAuthUnavailable,
		clitext.HostFaultOAuthUnnamed,
		clitext.HostFaultOAuthNeedsSignIn,
		clitext.HostFaultOAuthLoopback,
		clitext.HostFaultOAuthBusy,
		clitext.HostFaultOAuthTokensBusy,
		clitext.HostFaultRemoveAgain,
		clitext.HostFaultOAuthNameBusy,
		clitext.HostFaultOAuthClientID,
	}
}
