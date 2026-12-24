package mcp

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestParseServersSortsByName(t *testing.T) {
	servers, err := ParseServers([]byte(`{"mcpServers":{"zeta":{"command":"z"},"alpha":{"command":"a"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(servers))
	for _, server := range servers {
		names = append(names, server.Name)
	}
	if want := []string{"alpha", "zeta"}; !slices.Equal(names, want) {
		t.Fatalf("names = %v, want %v", names, want)
	}
}

func TestParseServersRefusesAnEmptyName(t *testing.T) {
	_, err := ParseServers([]byte(`{"mcpServers":{" ":{"command":"mcp"}}}`))
	if !errors.Is(err, ErrEmptyServerName) {
		t.Fatalf("ParseServers error = %v, want ErrEmptyServerName", err)
	}
}

func TestParseServersRefusesALocalServerWithoutCommand(t *testing.T) {
	tests := []struct {
		name string
		raw  string
	}{
		{name: "type-less", raw: `{"mcpServers":{"broken":{"args":["x"]}}}`},
		{name: "declared stdio", raw: `{"mcpServers":{"broken":{"type":"stdio","command":" "}}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseServers([]byte(tt.raw))
			if !errors.Is(err, ErrMissingCommand) {
				t.Fatalf("ParseServers error = %v, want ErrMissingCommand", err)
			}
		})
	}
}

func TestParseServersKeepsRemoteServersWithoutCommand(t *testing.T) {
	servers, err := ParseServers([]byte(`{"mcpServers":{"remote":{"type":"http","url":"https://example.invalid/mcp"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(servers) != 1 || servers[0].Transport() != "http" || servers[0].Stdio() {
		t.Fatalf("servers = %+v, want one http server that is not stdio", servers)
	}
}

func TestParseServersRefusesMalformedJSON(t *testing.T) {
	_, err := ParseServers([]byte(`{"mcpServers":`))
	if err == nil || !strings.Contains(err.Error(), "parse mcp.json") {
		t.Fatalf("ParseServers error = %v, want a parse error", err)
	}
}

func TestParseServersRefusesAnInvalidNameOrEnvKey(t *testing.T) {
	_, err := ParseServers([]byte(`{"mcpServers":{"my.server":{"command":"x"}}}`))
	if refused, ok := errors.AsType[*InvalidNameError](err); !ok || refused.Name != "my.server" {
		t.Fatalf("ParseServers = %v, want InvalidNameError on my.server", err)
	}
	_, err = ParseServers([]byte(`{"mcpServers":{"docs":{"command":"x","env":{"A=B":"v"}}}}`))
	if _, ok := errors.AsType[*InvalidEnvKeyError](err); !ok {
		t.Fatalf("ParseServers = %v, want InvalidEnvKeyError", err)
	}
}
