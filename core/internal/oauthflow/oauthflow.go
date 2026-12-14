// Package oauthflow runs the OAuth 2.0 installed application sign in of a connector kind on the host: PKCE, a state compared in constant time, a loopback redirect on a port the system picks, a bounded wait, and the refresh of the access token before it expires.
package oauthflow

import (
	"errors"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	// DefaultWait bounds how long a sign in waits for the operator to finish it in the browser.
	DefaultWait     = 10 * time.Minute
	refreshSkew     = 60 * time.Second
	maxAnswerBytes  = 64 << 10
	requestTimeout  = 30 * time.Second
	revokeTimeout   = 10 * time.Second
	defaultLifetime = time.Hour
	answerDrain     = 2 * time.Second
)

// Pages are the texts of the page the browser gets after the provider's redirect.
type Pages struct {
	Success string
	Failure string
}

var (
	// ErrProviderRefused reports a provider that refused the sign in or its token exchange, without saying why to the operator's log.
	ErrProviderRefused = localized.NewSentinel(clitext.HostFaultOAuthRefused, "the provider refused the sign in")
	// ErrProviderUnavailable reports a token request the provider could not answer as a refusal: the tokens stay held, and the request can be tried again.
	ErrProviderUnavailable = localized.NewSentinel(clitext.HostFaultOAuthUnavailable, "the provider could not answer the token request: try again later")
	// ErrFlowLate reports a sign in the operator did not finish before its deadline.
	ErrFlowLate = localized.NewSentinel(clitext.HostFaultOAuthLate, "the operator did not finish the sign in before the deadline")
	// ErrFlowBusy reports a sign in of the same family while another waits for the operator.
	ErrFlowBusy = localized.NewSentinel(clitext.HostFaultOAuthBusy, "another sign in of this family is waiting for the operator")
	// ErrLoopbackBusy reports that the loopback address of the redirect could not be listened on.
	ErrLoopbackBusy = localized.NewSentinel(clitext.HostFaultOAuthLoopback, "the loopback address of the sign in could not be listened on")
	// ErrNoLink reports a sign in started without the function that shows the operator its link.
	ErrNoLink = errors.New("a sign in needs a function that shows the operator its link")
	// ErrNoAccessToken reports a token answer without an access token.
	ErrNoAccessToken = errors.New("the provider answered no access token")
	// ErrReconnect reports an instance whose refresh the provider refused: the operator signs in again, and the other instances are unaffected.
	ErrReconnect = localized.NewSentinel(clitext.HostFaultOAuthReconnect, "the provider refused the refresh of this instance: sign in again")
	// ErrUnnamedRefusal reports a refresh the provider refused without a code it names: the tokens are kept and the instance is marked to sign in again.
	ErrUnnamedRefusal = localized.NewSentinel(clitext.HostFaultOAuthUnnamed, "the provider refused the refresh without naming a reason: this instance is marked to sign in again, its tokens are kept")
	// ErrNeedsSignIn reports an instance marked to sign in again, whose refresh the host no longer asks the provider for.
	ErrNeedsSignIn = localized.NewSentinel(clitext.HostFaultOAuthNeedsSignIn, "this instance is marked to sign in again: remove it, then add it again")
	// ErrTokensBusy reports a remove or a refresh that gave up waiting for a refresh of the same instance in flight: nothing was written.
	ErrTokensBusy = localized.NewSentinel(clitext.HostFaultOAuthTokensBusy, "the tokens of this instance are being refreshed: try again once the refresh ends")
	// ErrForbiddenAddress reports a call whose provider name resolved to an address the sign in may not reach.
	ErrForbiddenAddress = errors.New("the provider name resolves to an address the sign in may not reach")
	// ErrInsecureRedirect reports a provider that redirected the sign in to a target that is not https.
	ErrInsecureRedirect = errors.New("the provider redirected the sign in to a target that is not https")
	// ErrNoTokens reports an instance the host holds no token for.
	ErrNoTokens = localized.NewSentinel(clitext.HostFaultOAuthNoTokens, "the host holds no token for this instance: sign in again")
)

// Tokens are the tokens of one instance. They never leave the host except the
// access token, which the host hands to the plugin under its access token key.
type Tokens struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	Expiry       time.Time `json:"expiry"`
	NeedsSignIn  bool      `json:"needs_sign_in,omitempty"`
}

// String hides the tokens, so that a log or a message printing them shows none.
func (t Tokens) String() string {
	return "oauthflow.Tokens(redacted)"
}

// Fresh reports whether the access token is still valid at now, with the margin a refresh needs.
func (t Tokens) Fresh(now time.Time) bool {
	return t.AccessToken != "" && !t.Expiry.IsZero() && now.Add(refreshSkew).Before(t.Expiry)
}
