package mcpweight

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/agent"
)

func TestUnauthorizedReportsA401OfTheServer(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "Bearer AT-old" {
			writer.WriteHeader(http.StatusUnauthorized)
			return
		}
		writer.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)
	refused, err := Unauthorized(t.Context(), http.DefaultClient, agent.MCPServer{URL: server.URL, Headers: map[string]string{"Authorization": "Bearer AT-stale"}})
	if err != nil {
		t.Fatalf("Unauthorized: %v", err)
	}
	if !refused {
		t.Fatal("a 401 of the server was not reported as unauthorized")
	}
}

func TestUnauthorizedReportsAnAcceptedRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "Bearer AT-new" {
			writer.WriteHeader(http.StatusUnauthorized)
			return
		}
		writer.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)
	refused, err := Unauthorized(t.Context(), http.DefaultClient, agent.MCPServer{URL: server.URL, Headers: map[string]string{"Authorization": "Bearer AT-new"}})
	if err != nil {
		t.Fatalf("Unauthorized: %v", err)
	}
	if refused {
		t.Fatal("an accepted request was reported as unauthorized")
	}
}

func TestUnauthorizedSendsTheInitializeRequestOfTheServer(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost || request.Header.Get("Content-Type") != "application/json" {
			writer.WriteHeader(http.StatusBadRequest)
			return
		}
		writer.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)
	refused, err := Unauthorized(t.Context(), http.DefaultClient, agent.MCPServer{URL: server.URL})
	if err != nil {
		t.Fatalf("Unauthorized: %v", err)
	}
	if refused {
		t.Fatal("the probe was not sent as a JSON POST")
	}
}
