package agenttools

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"strings"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/daemonclient"
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpcmd"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/core/statedir"
)

var errMCPHeaderNoDaemon = localized.NewSentinel(clitext.HostFaultMcpHeaderNoDaemon, "herrscher mcp header: no daemon answers on the operator socket")

// RunMCPHeader is the headers helper's side: it asks the daemon for the named server's headers for this session and writes them to out as JSON.
func RunMCPHeader(ctx context.Context, layout runtimedir.Layout, out io.Writer, name string) error {
	headers, err := fetchMCPHeaders(ctx, layout, name, false)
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

// fetchMCPHeaders asks the daemon for the headers of the named OAuth server for the session this process runs in, renewing the token first when renew is set.
func fetchMCPHeaders(ctx context.Context, layout runtimedir.Layout, name string, renew bool) (map[string]string, error) {
	served, err := daemonclient.ServedInstance(statedir.DefaultStatePath(), "")
	if err != nil {
		return nil, err
	}
	argv := mcpcmd.HeaderArgs(strings.TrimSpace(os.Getenv(envx.SessionVar)), name, renew)
	answer, handled, err := daemonlink.Forward(authz.WithCallerToken(ctx, os.Getenv(envx.SessionTokenVar)), layout, daemonlink.CommandTarget(layout, served), argv)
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
