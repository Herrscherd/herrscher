package mcpauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

type fakeServer struct {
	t        *testing.T
	server   *httptest.Server
	methods  []string
	register func(w http.ResponseWriter, r *http.Request)
}

func newFakeServer(t *testing.T, methods []string, registration bool) *fakeServer {
	t.Helper()
	fake := &fakeServer{t: t, methods: methods}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/oauth-protected-resource/mcp", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]any{"resource": fake.server.URL + "/mcp", "authorization_servers": []string{fake.server.URL + "/auth"}})
	})
	mux.HandleFunc("/.well-known/oauth-authorization-server/auth", func(w http.ResponseWriter, _ *http.Request) {
		document := map[string]any{
			"authorization_endpoint":           fake.server.URL + "/auth/authorize",
			"token_endpoint":                   fake.server.URL + "/auth/token",
			"code_challenge_methods_supported": methods,
		}
		if registration {
			document["registration_endpoint"] = fake.server.URL + "/auth/register"
		}
		writeJSON(w, document)
	})
	mux.HandleFunc("/auth/register", func(w http.ResponseWriter, r *http.Request) {
		if fake.register != nil {
			fake.register(w, r)
			return
		}
		writeJSON(w, map[string]any{"client_id": "client-1"})
	})
	fake.server = httptest.NewTLSServer(mux)
	t.Cleanup(fake.server.Close)
	return fake
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		panic(err)
	}
}

func TestDiscoverFindsTheAuthorizationServer(t *testing.T) {
	fake := newFakeServer(t, []string{"S256"}, true)
	meta, err := Discover(context.Background(), fake.server.Client(), fake.server.URL+"/mcp")
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if meta.AuthURL != fake.server.URL+"/auth/authorize" || meta.TokenURL != fake.server.URL+"/auth/token" {
		t.Fatalf("endpoints = %+v", meta)
	}
	if meta.Resource != fake.server.URL+"/mcp" || meta.RegistrationURL != fake.server.URL+"/auth/register" {
		t.Fatalf("resource or registration = %+v", meta)
	}
}

func TestDiscoverRefusesWithoutS256(t *testing.T) {
	fake := newFakeServer(t, []string{"plain"}, true)
	_, err := Discover(context.Background(), fake.server.Client(), fake.server.URL+"/mcp")
	if !errors.Is(err, ErrNoPKCE) {
		t.Fatalf("err = %v, want ErrNoPKCE", err)
	}
}

func TestDiscoverRefusesAnInsecureServer(t *testing.T) {
	_, err := Discover(context.Background(), http.DefaultClient, "http://127.0.0.1:1/mcp")
	if !errors.Is(err, ErrInsecureEndpoint) {
		t.Fatalf("err = %v, want ErrInsecureEndpoint", err)
	}
}

func TestDiscoverRefusesAServerWithoutMetadata(t *testing.T) {
	fake := newFakeServer(t, []string{"S256"}, true)
	_, err := Discover(context.Background(), fake.server.Client(), fake.server.URL+"/unknown")
	if !errors.Is(err, ErrNoResourceMetadata) {
		t.Fatalf("err = %v, want ErrNoResourceMetadata", err)
	}
}

func TestRegisterReturnsTheClientIdentifier(t *testing.T) {
	fake := newFakeServer(t, []string{"S256"}, true)
	var sent map[string]any
	fake.register = func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&sent); err != nil {
			t.Errorf("decode: %v", err)
		}
		w.WriteHeader(http.StatusCreated)
		writeJSON(w, map[string]any{"client_id": "client-42"})
	}
	meta := Metadata{RegistrationURL: fake.server.URL + "/auth/register"}
	id, err := Register(context.Background(), fake.server.Client(), meta)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if id != "client-42" {
		t.Fatalf("id = %q", id)
	}
	if sent["token_endpoint_auth_method"] != "none" || fmt.Sprint(sent["redirect_uris"]) != "[http://127.0.0.1/callback]" {
		t.Fatalf("registration request = %v", sent)
	}
}

func TestRegisterRefusesASecret(t *testing.T) {
	fake := newFakeServer(t, []string{"S256"}, true)
	fake.register = func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]any{"client_id": "client-42", "client_secret": "shh"})
	}
	_, err := Register(context.Background(), fake.server.Client(), Metadata{RegistrationURL: fake.server.URL + "/auth/register"})
	if !errors.Is(err, ErrConfidentialClient) {
		t.Fatalf("err = %v, want ErrConfidentialClient", err)
	}
}

func TestRegisterNeedsARegistrationEndpoint(t *testing.T) {
	_, err := Register(context.Background(), http.DefaultClient, Metadata{})
	if !errors.Is(err, ErrNoRegistration) {
		t.Fatalf("err = %v, want ErrNoRegistration", err)
	}
}
