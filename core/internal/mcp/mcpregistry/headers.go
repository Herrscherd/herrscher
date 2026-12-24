package mcpregistry

import (
	"context"
	"errors"

	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpauth"
)

// SessionHeaders returns the headers that sign the session in to the server, to a caller that holds the token of the session. With renew the access token is renewed first.
func (r *Registry) SessionHeaders(ctx context.Context, session, name string, renew bool) (map[string]string, error) {
	if !r.needs.Sessions.HoldsToken(ctx, session) {
		return nil, refuse(RefusedCaller, session)
	}
	person, known := r.needs.Sessions.Person(session)
	record, registered := r.needs.Store.FindMCPServer(name)
	if !known || !registered || record.OAuth == nil || record.Owner == "" || record.Owner != person {
		return nil, refuse(RefusedHeaders, name)
	}
	server, err := resolveRecord(ctx, record, r.needs.Keeper, renew)
	switch {
	case ProviderUnavailable(err):
		return nil, refuseFor(err, RefusedHeadersProvider, name)
	case NeedsSignIn(err):
		return nil, refuseFor(errors.Join(err, markSignInNeeded(r.needs.Store, name)), RefusedHeaders, name)
	case errors.Is(err, mcpauth.ErrInsecureServer):
		return nil, refuseFor(err, RefusedHeadersTransport, name)
	case err != nil:
		return nil, err
	case len(server.Headers) == 0:
		return nil, refuse(RefusedHeaders, name)
	}
	return server.Headers, nil
}
