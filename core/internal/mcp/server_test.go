package mcp

import "testing"

func TestServerTransport(t *testing.T) {
	tests := []struct {
		name   string
		server Server
		want   string
	}{
		{name: "declared type wins", server: Server{Type: "sse", Command: "x"}, want: "sse"},
		{name: "command means stdio", server: Server{Command: "x"}, want: TransportStdio},
		{name: "url means url", server: Server{URL: "https://example.invalid"}, want: "url"},
		{name: "nothing is unknown", server: Server{}, want: "unknown"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.server.Transport(); got != tt.want {
				t.Fatalf("Transport() = %q, want %q", got, tt.want)
			}
		})
	}
}
