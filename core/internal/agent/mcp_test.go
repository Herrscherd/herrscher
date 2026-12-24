package agent

import "testing"

func TestMCPServerTransport(t *testing.T) {
	tests := []struct {
		name   string
		server MCPServer
		want   string
	}{
		{name: "declared type wins", server: MCPServer{Type: "sse", Command: "x"}, want: "sse"},
		{name: "command means stdio", server: MCPServer{Command: "x"}, want: TransportStdio},
		{name: "url means url", server: MCPServer{URL: "https://example.invalid"}, want: "url"},
		{name: "nothing is unknown", server: MCPServer{}, want: "unknown"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.server.Transport(); got != tt.want {
				t.Fatalf("Transport() = %q, want %q", got, tt.want)
			}
		})
	}
}
