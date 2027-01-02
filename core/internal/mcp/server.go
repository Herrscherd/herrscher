package mcp

import "slices"

// The transports a registered MCP server can use: a local process, or a remote server reached over HTTP or SSE.
const (
	TransportStdio = "stdio"
	TransportHTTP  = "http"
	TransportSSE   = "sse"
)

const transportURL = "url"

// Transports lists the transports a registered MCP server can use, in the order they are declared.
func Transports() []string {
	return []string{TransportStdio, TransportHTTP, TransportSSE}
}

// ParseTransport reads the name of a transport, where url is another word for http, and reports false for a word that names none.
func ParseTransport(word string) (string, bool) {
	if word == transportURL {
		return TransportHTTP, true
	}
	return word, slices.Contains(Transports(), word)
}

// Server is a registered MCP server ready to be reached: its record with the values of its environment and, for an OAuth server, its token.
type Server struct {
	Name       string
	Type       string
	URL        string
	Command    string
	Args       []string
	Env        map[string]string
	Headers    map[string]string
	Disabled   bool
	Unused     bool
	OAuth      bool
	AlwaysLoad bool
}

// Transport names how the server is reached: its declared type, else stdio for a command, else url for a URL.
func (s Server) Transport() string {
	switch {
	case s.Type != "":
		return s.Type
	case s.Command != "":
		return TransportStdio
	case s.URL != "":
		return transportURL
	}
	return "unknown"
}

// Stdio reports whether the server is started as a local process.
func (s Server) Stdio() bool {
	return s.Transport() == TransportStdio
}
