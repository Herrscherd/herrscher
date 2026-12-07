package mcpweight

import (
	"context"
	"net/http"
	"strings"

	"github.com/Herrscherd/herrscher/core/internal/agent"
)

const initializeRequest = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"herrscher","version":"1"}}}`

// Unauthorized reports whether the HTTP MCP server of server answers 401 to an initialize request that carries the headers of server.
func Unauthorized(ctx context.Context, client *http.Client, server agent.MCPServer) (bool, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL, strings.NewReader(initializeRequest))
	if err != nil {
		return false, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	for key, value := range server.Headers {
		request.Header.Set(key, value)
	}
	response, err := client.Do(request)
	if err != nil {
		return false, err
	}
	return response.StatusCode == http.StatusUnauthorized, response.Body.Close()
}
