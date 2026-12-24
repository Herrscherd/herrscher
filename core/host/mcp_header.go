package host

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"strings"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpcmd"
	"github.com/Herrscherd/herrscher/core/localized"
)

var errMCPHeaderNoDaemon = localized.NewSentinel(clitext.HostFaultMcpHeaderNoDaemon, "herrscher mcp header: no daemon answers on the operator socket")

// RunMCPHeader is the headers helper's side: it asks the daemon for the named server's headers for this session and writes them to out as JSON.
func RunMCPHeader(ctx context.Context, layout RuntimeLayout, owner *clitext.Messages, out io.Writer, name string) error {
	headers, err := FetchMCPHeaders(ctx, layout, owner, name, false)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(headers)
	if err != nil {
		return err
	}
	_, err = out.Write(append(payload, '\n'))
	return err
}

// FetchMCPHeaders asks the daemon for the headers of the named OAuth server for the session this process runs in, renewing the token first when renew is set.
func FetchMCPHeaders(ctx context.Context, layout RuntimeLayout, owner *clitext.Messages, name string, renew bool) (map[string]string, error) {
	served, err := ServedInstanceID(DefaultStatePath(), "")
	if err != nil {
		return nil, err
	}
	target := commandSocketTargetFrom(layout, func() string { return served })
	argv := mcpcmd.HeaderArgs(strings.TrimSpace(os.Getenv(SessionVar)), name, renew)
	answer, handled, err := dispatchToOperatorDaemon(authz.WithCallerToken(ctx, os.Getenv(TokenVar)), owner, layout, target, argv)
	switch {
	case !handled:
		return nil, errMCPHeaderNoDaemon
	case err != nil:
		return nil, err
	}
	var headers map[string]string
	if err := json.Unmarshal([]byte(answer), &headers); err != nil {
		return nil, err
	}
	return headers, nil
}
