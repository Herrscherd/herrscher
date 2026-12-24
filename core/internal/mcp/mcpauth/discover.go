// Package mcpauth discovers the OAuth endpoints of a remote MCP server and registers herrscher with them.
package mcpauth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
)

var (
	// ErrNoResourceMetadata reports an MCP server that publishes no protected resource metadata.
	ErrNoResourceMetadata = errors.New("the MCP server publishes no protected resource metadata")
	// ErrNoAuthServer reports a protected resource that names no authorization server.
	ErrNoAuthServer = errors.New("the protected resource names no authorization server")
	// ErrNoAuthMetadata reports an authorization server that publishes no usable metadata.
	ErrNoAuthMetadata = errors.New("the authorization server publishes no metadata")
	// ErrNoPKCE reports an authorization server that does not support PKCE with S256.
	ErrNoPKCE = errors.New("the authorization server does not support PKCE with S256")
	// ErrNoRegistration reports an authorization server without dynamic client registration.
	ErrNoRegistration = errors.New("the authorization server offers no dynamic client registration")
	// ErrConfidentialClient reports a registration that returned a client secret.
	ErrConfidentialClient = errors.New("the authorization server gave a client secret to a dynamic client")
	// ErrRegistrationRefused reports a dynamic client registration the server refused.
	ErrRegistrationRefused = errors.New("the authorization server refused the client registration")
	// ErrInsecureEndpoint reports an endpoint that is not https.
	ErrInsecureEndpoint = errors.New("the MCP server metadata names an endpoint that is not https")
	// ErrInsecureServer reports an MCP server URL that is not https, so its token would travel in clear.
	ErrInsecureServer = errors.New("the MCP server URL is not https, so its token would travel in clear")
	// ErrDiscoveryFailed reports a metadata or registration request that could not reach its server.
	ErrDiscoveryFailed = errors.New("the MCP server or its authorization server could not be reached")
)

const (
	// RedirectURI is the loopback redirect registered for herrscher; RFC 8252 lets any loopback port match it.
	RedirectURI   = "http://127.0.0.1/callback"
	clientName    = "herrscher"
	maxBodyBytes  = 1 << 20
	resourceWell  = "/.well-known/oauth-protected-resource"
	serverWell    = "/.well-known/oauth-authorization-server"
	openIDWell    = "/.well-known/openid-configuration"
	challengeS256 = "S256"
)

// Metadata is what discovery learns of an MCP server and its authorization server.
type Metadata struct {
	Resource        string
	AuthURL         string
	TokenURL        string
	RegistrationURL string
}

type resourceDocument struct {
	Resource             string   `json:"resource"`
	AuthorizationServers []string `json:"authorization_servers"`
}

type serverDocument struct {
	AuthorizationEndpoint string   `json:"authorization_endpoint"`
	TokenEndpoint         string   `json:"token_endpoint"`
	RegistrationEndpoint  string   `json:"registration_endpoint"`
	CodeChallengeMethods  []string `json:"code_challenge_methods_supported"`
}

// Discover finds the authorization server of the MCP server at serverURL and checks that it supports PKCE with S256.
func Discover(ctx context.Context, client *http.Client, serverURL string) (Metadata, error) {
	client = oauthflow.GuardRedirects(client)
	resource, err := fetchResource(ctx, client, serverURL)
	if err != nil {
		return Metadata{}, err
	}
	if len(resource.AuthorizationServers) == 0 {
		return Metadata{}, ErrNoAuthServer
	}
	server, err := fetchServer(ctx, client, resource.AuthorizationServers[0])
	if err != nil {
		return Metadata{}, err
	}
	if !slices.Contains(server.CodeChallengeMethods, challengeS256) {
		return Metadata{}, ErrNoPKCE
	}
	if server.AuthorizationEndpoint == "" || server.TokenEndpoint == "" {
		return Metadata{}, ErrNoAuthMetadata
	}
	meta := Metadata{
		Resource:        serverURL,
		AuthURL:         server.AuthorizationEndpoint,
		TokenURL:        server.TokenEndpoint,
		RegistrationURL: server.RegistrationEndpoint,
	}
	if resource.Resource != "" {
		meta.Resource = resource.Resource
	}
	for _, endpoint := range []string{meta.AuthURL, meta.TokenURL, meta.RegistrationURL} {
		if endpoint != "" && !secure(endpoint) {
			return Metadata{}, ErrInsecureEndpoint
		}
	}
	return meta, nil
}

func fetchResource(ctx context.Context, client *http.Client, serverURL string) (resourceDocument, error) {
	parsed, err := url.Parse(serverURL)
	if err != nil {
		return resourceDocument{}, ErrNoResourceMetadata
	}
	origin := parsed.Scheme + "://" + parsed.Host
	candidates := []string{origin + resourceWell + strings.TrimSuffix(parsed.Path, "/"), origin + resourceWell}
	for _, candidate := range candidates {
		var document resourceDocument
		found, err := getJSON(ctx, client, candidate, &document)
		if err != nil {
			return resourceDocument{}, err
		}
		if found {
			return document, nil
		}
	}
	return resourceDocument{}, ErrNoResourceMetadata
}

func fetchServer(ctx context.Context, client *http.Client, authServer string) (serverDocument, error) {
	parsed, err := url.Parse(authServer)
	if err != nil {
		return serverDocument{}, ErrNoAuthMetadata
	}
	origin := parsed.Scheme + "://" + parsed.Host
	path := strings.TrimSuffix(parsed.Path, "/")
	candidates := []string{origin + serverWell + path, origin + openIDWell + path, strings.TrimSuffix(authServer, "/") + openIDWell}
	for _, candidate := range candidates {
		var document serverDocument
		found, err := getJSON(ctx, client, candidate, &document)
		if err != nil {
			return serverDocument{}, err
		}
		if found {
			return document, nil
		}
	}
	return serverDocument{}, ErrNoAuthMetadata
}

func getJSON(ctx context.Context, client *http.Client, target string, out any) (bool, error) {
	if !secure(target) {
		return false, ErrInsecureEndpoint
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, http.NoBody)
	if err != nil {
		return false, errors.Join(ErrDiscoveryFailed, err)
	}
	request.Header.Set("Accept", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return false, fmt.Errorf("%w: %w", ErrDiscoveryFailed, err)
	}
	return readJSON(response, out), response.Body.Close()
}

func readJSON(response *http.Response, out any) bool {
	if response.StatusCode != http.StatusOK {
		return false
	}
	return json.NewDecoder(io.LimitReader(response.Body, maxBodyBytes)).Decode(out) == nil
}

// Register registers herrscher as a public client with the authorization server and returns its client identifier.
func Register(ctx context.Context, client *http.Client, meta Metadata) (string, error) {
	client = oauthflow.GuardRedirects(client)
	if meta.RegistrationURL == "" {
		return "", ErrNoRegistration
	}
	body, err := json.Marshal(map[string]any{
		"client_name":                clientName,
		"redirect_uris":              []string{RedirectURI},
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
	})
	if err != nil {
		return "", err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, meta.RegistrationURL, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrDiscoveryFailed, err)
	}
	clientID, err := readRegistration(response)
	return clientID, errors.Join(err, response.Body.Close())
}

func readRegistration(response *http.Response) (string, error) {
	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusCreated {
		return "", fmt.Errorf("%w: status %d", ErrRegistrationRefused, response.StatusCode)
	}
	var reply struct {
		ClientID     string `json:"client_id"`
		ClientSecret string `json:"client_secret"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, maxBodyBytes)).Decode(&reply); err != nil {
		return "", ErrRegistrationRefused
	}
	if reply.ClientSecret != "" {
		return "", ErrConfidentialClient
	}
	if reply.ClientID == "" {
		return "", ErrRegistrationRefused
	}
	return reply.ClientID, nil
}

// CheckServerURL refuses the URL of an OAuth MCP server unless it is https.
func CheckServerURL(target string) error {
	if !secure(target) {
		return ErrInsecureServer
	}
	return nil
}

func secure(target string) bool {
	parsed, err := url.Parse(target)
	return err == nil && parsed.Scheme == "https" && parsed.Host != ""
}
