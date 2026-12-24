package mcpregistry

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpauth"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
)

// Prompt is how a sign in reaches the person who does it: Link receives the address to open, and Pages answer the browser at the end.
type Prompt struct {
	Pages oauthflow.Pages
	Link  func(address string)
}

// SignInOwner names whose sign in the server of record uses: its owner, or local while nobody signed in.
func SignInOwner(record mcp.Record, local string) string {
	if record.Owner == "" {
		return local
	}
	return record.Owner
}

// Connect signs the local person in to a remote server, then restarts it and lets the turns that waited for this sign in go on.
func (r *Registry) Connect(ctx context.Context, name string, prompt Prompt) (mcp.Record, error) {
	record, err := r.find(name)
	if err != nil {
		return mcp.Record{}, err
	}
	if record.URL == "" {
		return mcp.Record{}, refuse(RefusedNotRemote, name)
	}
	if SignInOwner(record, r.needs.LocalPerson) != r.needs.LocalPerson {
		return mcp.Record{}, refuse(RefusedOtherOwner, name)
	}
	signed, tokens, err := r.authorize(ctx, record.URL, prompt)
	if err != nil {
		return mcp.Record{}, refuseFor(err, RefusedConnect, name)
	}
	if _, updateErr := r.needs.Store.UpdateMCPServer(name, func(server *mcp.Record) {
		server.OAuth = signed
		server.Owner = r.needs.LocalPerson
		server.Status, server.Cause, server.Journal = mcp.StatusPending, "", ""
	}); updateErr != nil {
		return mcp.Record{}, updateErr
	}
	if saveErr := r.needs.Keeper.SaveTokens(ctx, name, tokens); saveErr != nil {
		return mcp.Record{}, refuseFor(saveErr, RefusedVault, name)
	}
	restarted, err := r.Restart(ctx, name)
	if err != nil {
		return mcp.Record{}, err
	}
	r.needs.Sessions.SignedIn(r.needs.LocalPerson)
	return restarted, nil
}

func (r *Registry) authorize(ctx context.Context, url string, prompt Prompt) (*mcp.OAuth, oauthflow.Tokens, error) {
	if err := mcpauth.CheckServerURL(url); err != nil {
		return nil, oauthflow.Tokens{}, err
	}
	client := r.needs.Keeper.Client()
	meta, err := mcpauth.Discover(ctx, client, url)
	if err != nil {
		return nil, oauthflow.Tokens{}, err
	}
	clientID, err := mcpauth.Register(ctx, client, meta)
	if err != nil {
		return nil, oauthflow.Tokens{}, err
	}
	tokens, err := oauthflow.Authorize(ctx, oauthflow.Request{
		Endpoint: contracts.OAuthEndpoint{AuthURL: meta.AuthURL, TokenURL: meta.TokenURL, ClientID: clientID},
		Pages:    prompt.Pages,
		Link:     prompt.Link,
		Client:   client,
		Gate:     &r.signIn,
		Resource: meta.Resource,
	})
	if err != nil {
		return nil, oauthflow.Tokens{}, err
	}
	return &mcp.OAuth{AuthURL: meta.AuthURL, TokenURL: meta.TokenURL, ClientID: clientID, Resource: meta.Resource}, tokens, nil
}
