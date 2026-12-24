package host

import (
	"context"
	"errors"
	"io"
	"strings"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcprelay"
	"github.com/Herrscherd/herrscher/core/localized"
)

// RunMCPRelay serves the stdio side of a relay for the named OAuth server, forwarding to its upstream URL.
func RunMCPRelay(ctx context.Context, layout RuntimeLayout, owner *clitext.Messages, requests io.Reader, out io.Writer, name, upstream string) error {
	headers := func(ctx context.Context, renew bool) (map[string]string, error) {
		return FetchMCPHeaders(ctx, layout, owner, name, renew)
	}
	lang := clitext.ClientLanguage()
	describe := func(err error) string {
		return relayFailureText(owner, lang, err)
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
		return relayFailure{mcprelay.ErrUnauthorized, clitext.McpRelayUnauthorized, false}, true
	case errors.Is(err, mcprelay.ErrStatus):
		return relayFailure{mcprelay.ErrStatus, clitext.McpRelayStatus, true}, true
	case errors.Is(err, mcprelay.ErrStalled):
		return relayFailure{mcprelay.ErrStalled, clitext.McpRelayStalled, false}, true
	case errors.Is(err, mcprelay.ErrTooLarge):
		return relayFailure{mcprelay.ErrTooLarge, clitext.McpRelayTooLarge, false}, true
	case errors.Is(err, mcprelay.ErrUnreachable):
		return relayFailure{mcprelay.ErrUnreachable, clitext.McpRelayUnreachable, true}, true
	case errors.Is(err, mcprelay.ErrUnparsable):
		return relayFailure{mcprelay.ErrUnparsable, clitext.McpRelayUnparsable, true}, true
	case errors.Is(err, mcprelay.ErrInsecureRedirect):
		return relayFailure{mcprelay.ErrInsecureRedirect, clitext.McpRelayInsecureRedirect, false}, true
	case errors.Is(err, mcprelay.ErrTooManyRedirects):
		return relayFailure{mcprelay.ErrTooManyRedirects, clitext.McpRelayTooManyRedirects, false}, true
	}
	return relayFailure{}, false
}

func relayFailureText(messages *clitext.Messages, lang i18n.Language, err error) string {
	failure, known := relayFailureOf(err)
	if !known {
		return errorText(messages, lang, err)
	}
	var cause error
	if failure.detailed {
		cause = localized.CauseError(strings.TrimPrefix(err.Error(), failure.sentinel.Error()+": "))
	}
	return messages.CausedText(lang, cause, failure.key, nil)
}
