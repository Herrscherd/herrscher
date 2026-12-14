package host

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/mcpauth"
	"github.com/Herrscherd/herrscher/core/internal/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	verbMCPHeader               = "header"
	paramRenew                  = "renew"
	renewRequested              = "true"
	mcpHeaderUnauthenticatedKey = "mcp.header_unauthenticated"
	mcpHeaderNotYoursKey        = "mcp.header_not_yours"
	mcpHeaderUnavailableKey     = "mcp.header_unavailable"
	mcpHeaderInsecureKey        = "mcp.header_insecure"
)

var (
	errMCPHeaderUnauthenticated = localized.NewSentinel(clitext.HostFaultMcpHeaderUnauthenticated, "mcp header refused: the caller does not hold this session's token")
	errMCPHeaderNotYours        = localized.NewSentinel(clitext.HostFaultMcpHeaderNotYours, "mcp header refused: the server is not signed in for this session")
	errMCPHeaderUnavailable     = localized.NewSentinel(clitext.HostFaultMcpHeaderUnavailable, "mcp header unavailable: the provider did not answer in time")
	errMCPHeaderNoDaemon        = localized.NewSentinel(clitext.HostFaultMcpHeaderNoDaemon, "herrscher mcp header: no daemon answers on the operator socket")
)

func mcpHeaderVerb(messages *hostMessages, store *state.State, keeper *mcpregistry.Keeper, sessions *sessionTable) contracts.Cmd {
	return contracts.New(nsMCP, verbMCPHeader).
		Help(clitext.CmdHelpMCPHeader).
		ValueParam(paramSession, clitext.CmdParamMCPHeaderSession, true).
		ValueParam(paramName, clitext.CmdParamMCPName, true).
		ValueParam(paramRenew, clitext.CmdParamMCPHeaderRenew, false).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			session := strings.TrimSpace(input.Get(paramSession))
			if !sessions.tokenMatches(session, callerTokenFrom(ctx)) {
				return contracts.Result{}, wrapHost(messages, errMCPHeaderUnauthenticated, mcpHeaderUnauthenticatedKey, map[string]any{nameParam: session})
			}
			renew := strings.TrimSpace(input.Get(paramRenew)) == renewRequested
			headers, err := sessionMCPHeaders(ctx, messages, store, keeper, session, strings.TrimSpace(input.Get(paramName)), renew)
			if err != nil {
				return contracts.Result{}, err
			}
			payload, err := json.Marshal(headers)
			return contracts.DataResult(string(payload)), err
		})
}

func sessionMCPHeaders(ctx context.Context, messages *hostMessages, store *state.State, keeper *mcpregistry.Keeper, session, name string, renew bool) (map[string]string, error) {
	sess, sessionFound := store.FindSession(session)
	record, serverFound := store.FindMCPServer(name)
	if !sessionFound || !serverFound || record.OAuth == nil || record.Owner == "" || record.Owner != sess.Person {
		return nil, wrapHost(messages, errMCPHeaderNotYours, mcpHeaderNotYoursKey, map[string]any{nameParam: name})
	}
	server, err := resolveHeaders(ctx, record, keeper, renew)
	switch {
	case mcpregistry.ProviderUnavailable(err):
		return nil, wrapHost(messages, errMCPHeaderUnavailable, mcpHeaderUnavailableKey, map[string]any{nameParam: name})
	case mcpregistry.NeedsSignIn(err):
		if markErr := mcpregistry.MarkSignInNeeded(store, name); markErr != nil {
			return nil, errors.Join(markErr, wrapHost(messages, errMCPHeaderNotYours, mcpHeaderNotYoursKey, map[string]any{nameParam: name}))
		}
		return nil, wrapHost(messages, errMCPHeaderNotYours, mcpHeaderNotYoursKey, map[string]any{nameParam: name})
	case errors.Is(err, mcpauth.ErrInsecureServer):
		return nil, wrapHost(messages, err, mcpHeaderInsecureKey, map[string]any{nameParam: name})
	case err != nil:
		return nil, err
	case len(server.Headers) == 0:
		return nil, wrapHost(messages, errMCPHeaderNotYours, mcpHeaderNotYoursKey, map[string]any{nameParam: name})
	}
	return server.Headers, nil
}

func resolveHeaders(ctx context.Context, record state.MCPServer, keeper *mcpregistry.Keeper, renew bool) (agent.MCPServer, error) {
	if renew {
		return mcpregistry.Renew(ctx, record, keeper)
	}
	return mcpregistry.Resolve(ctx, record, keeper)
}

// RunMCPHeader is the headers helper's side: it asks the daemon for the named server's headers for this session and writes them to out as JSON.
func RunMCPHeader(ctx context.Context, layout RuntimeLayout, owner *Messages, out io.Writer, name string) error {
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
func FetchMCPHeaders(ctx context.Context, layout RuntimeLayout, owner *Messages, name string, renew bool) (map[string]string, error) {
	served, err := ServedInstanceID(DefaultStatePath(), "")
	if err != nil {
		return nil, err
	}
	target := commandSocketTargetFrom(layout, func() string { return served })
	argv := append([]string{nsMCP, verbMCPHeader}, cli.FlagArg(paramSession, strings.TrimSpace(os.Getenv(SessionVar)))...)
	argv = append(argv, cli.FlagArg(paramName, name)...)
	if renew {
		argv = append(argv, cli.FlagArg(paramRenew, renewRequested)...)
	}
	answer, handled, err := dispatchToOperatorDaemon(withCallerToken(ctx, os.Getenv(TokenVar)), owner.owner, layout, target, argv)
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
