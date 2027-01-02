// Package mcpname holds the name a provider gives the tool of an MCP server, mcp__<server>__<tool>, and reads it back.
package mcpname

import "strings"

const prefix = "mcp__"

// Tool returns the name a provider gives the tool of an MCP server: mcp__<server>__<tool>.
func Tool(server, tool string) string {
	return prefix + server + "__" + tool
}

// IsTool reports whether name has the shape of the name of an MCP tool.
func IsTool(name string) bool {
	return strings.HasPrefix(name, prefix)
}

// Split returns the server and the tool a name of an MCP tool stands for, among the servers known. The longest known server whose name and "__" begin the rest wins, so a server name may hold "__" itself. It reports false when no known server matches.
func Split(name string, servers []string) (string, string, bool) {
	rest, isTool := strings.CutPrefix(name, prefix)
	if !isTool {
		return "", "", false
	}
	server, found := "", false
	for _, candidate := range servers {
		if strings.HasPrefix(rest, candidate+"__") && (!found || len(candidate) > len(server)) {
			server, found = candidate, true
		}
	}
	if !found {
		return "", "", false
	}
	return server, strings.TrimPrefix(rest, server+"__"), true
}
