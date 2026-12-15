package host

import (
	"context"
	"errors"
	"io"
	"strings"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/mcprelay"
)

const (
	mcpRelayStatusKey           = "mcp.relay_status"
	mcpRelayUnauthorizedKey     = "mcp.relay_unauthorized"
	mcpRelayStalledKey          = "mcp.relay_stalled"
	mcpRelayTooLargeKey         = "mcp.relay_too_large"
	mcpRelayUnreachableKey      = "mcp.relay_unreachable"
	mcpRelayUnparsableKey       = "mcp.relay_unparsable"
	mcpRelayInsecureRedirectKey = "mcp.relay_insecure_redirect"
	mcpRelayTooManyRedirectsKey = "mcp.relay_too_many_redirects"
)

// RunMCPRelay serves the stdio side of a relay for the named OAuth server, forwarding to its upstream URL.
func RunMCPRelay(ctx context.Context, layout RuntimeLayout, owner *Messages, requests io.Reader, out io.Writer, name, upstream string) error {
	headers := func(ctx context.Context, renew bool) (map[string]string, error) {
		return FetchMCPHeaders(ctx, layout, owner, name, renew)
	}
	lang := clitext.ClientLanguage()
	describe := func(err error) string {
		return relayFailureText(owner.owner, lang, err)
	}
	return mcprelay.Serve(ctx, requests, out, mcprelay.Config{URL: upstream, Client: mcprelay.NewClient(), Headers: headers, Describe: describe})
}

type relayFailure struct {
	sentinel error
	key      clitext.Key
	detailed bool
}

func relayFailureOf(err error) (relayFailure, bool) {
	switch {
	case errors.Is(err, mcprelay.ErrUnauthorized):
		return relayFailure{mcprelay.ErrUnauthorized, mcpRelayUnauthorizedKey, false}, true
	case errors.Is(err, mcprelay.ErrStatus):
		return relayFailure{mcprelay.ErrStatus, mcpRelayStatusKey, true}, true
	case errors.Is(err, mcprelay.ErrStalled):
		return relayFailure{mcprelay.ErrStalled, mcpRelayStalledKey, false}, true
	case errors.Is(err, mcprelay.ErrTooLarge):
		return relayFailure{mcprelay.ErrTooLarge, mcpRelayTooLargeKey, false}, true
	case errors.Is(err, mcprelay.ErrUnreachable):
		return relayFailure{mcprelay.ErrUnreachable, mcpRelayUnreachableKey, true}, true
	case errors.Is(err, mcprelay.ErrUnparsable):
		return relayFailure{mcprelay.ErrUnparsable, mcpRelayUnparsableKey, true}, true
	case errors.Is(err, mcprelay.ErrInsecureRedirect):
		return relayFailure{mcprelay.ErrInsecureRedirect, mcpRelayInsecureRedirectKey, false}, true
	case errors.Is(err, mcprelay.ErrTooManyRedirects):
		return relayFailure{mcprelay.ErrTooManyRedirects, mcpRelayTooManyRedirectsKey, false}, true
	}
	return relayFailure{}, false
}

func relayFailureText(messages *hostMessages, lang i18n.Language, err error) string {
	failure, known := relayFailureOf(err)
	if !known {
		return errorTextIn(messages, lang, err)
	}
	params := make(map[string]any)
	if failure.detailed {
		params[detailParam] = strings.TrimPrefix(err.Error(), failure.sentinel.Error()+": ")
	}
	return messages.text(lang, failure.key, params)
}
