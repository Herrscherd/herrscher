package agenttools

import (
	"context"
	"io"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/errortext"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcprelay"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
)

// RunMCPRelay serves the stdio side of a relay for the named OAuth server, forwarding to its upstream URL.
func RunMCPRelay(ctx context.Context, layout runtimedir.Layout, owner *clitext.Messages, requests io.Reader, out io.Writer, name, upstream string) error {
	headers := func(ctx context.Context, renew bool) (map[string]string, error) {
		return fetchMCPHeaders(ctx, layout, name, renew)
	}
	lang := clitext.ClientLanguage()
	describe := func(err error) string {
		return errortext.Of(owner, lang, err)
	}
	return mcprelay.Serve(ctx, requests, out, mcprelay.Config{URL: upstream, Client: mcprelay.NewClient(), Headers: headers, Describe: describe})
}
