package mcp

// TransportStdio is the transport of an MCP server started as a local process.
const TransportStdio = "stdio"

const transportURL = "url"

// Server is a registered MCP server ready to be reached: its record with the values of its environment and, for an OAuth server, its token.
type Server struct {
	Name     string
	Type     string
	URL      string
	Command  string
	Args     []string
	Env      map[string]string
	Headers  map[string]string
	Disabled bool
	Unused   bool
	OAuth    bool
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
