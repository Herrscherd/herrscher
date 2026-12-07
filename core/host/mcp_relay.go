package host

import (
	"context"
	"io"
	"net/http"

	"github.com/Herrscherd/herrscher/core/internal/mcprelay"
)

// RunMCPRelay serves the stdio side of a relay for the named OAuth server, forwarding to its upstream URL.
func RunMCPRelay(ctx context.Context, layout RuntimeLayout, owner *Messages, requests io.Reader, out io.Writer, name, upstream string) error {
	headers := func(ctx context.Context, renew bool) (map[string]string, error) {
		return FetchMCPHeaders(ctx, layout, owner, name, renew)
	}
	return mcprelay.Serve(ctx, requests, out, mcprelay.Config{URL: upstream, Client: http.DefaultClient, Headers: headers})
}
