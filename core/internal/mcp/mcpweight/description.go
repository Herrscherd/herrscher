package mcpweight

import (
	"encoding/json"
	"strings"
	"unicode"

	"github.com/Herrscherd/herrscher/core/internal/mcp"
)

// MaxTextRunes is how many runes of a text a server gives the host keeps, once it is masked.
const MaxTextRunes = 200

type icon struct {
	Src string `json:"src"`
}

type serverInfo struct {
	Name        string `json:"name"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Icons       []icon `json:"icons"`
}

type listing struct {
	tools []json.RawMessage
	info  serverInfo
}

type initializeResult struct {
	ServerInfo serverInfo `json:"serverInfo"`
}

type toolDefinition struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Icons       []icon `json:"icons"`
}

func toolInfoOf(raw json.RawMessage) (mcp.ToolInfo, bool) {
	var definition toolDefinition
	if json.Unmarshal(raw, &definition) != nil || definition.Name == "" {
		return mcp.ToolInfo{}, false
	}
	return mcp.ToolInfo{Name: definition.Name, Description: definition.Description, Icon: iconOf(definition.Icons)}, true
}

func parseServerInfo(initialized json.RawMessage) serverInfo {
	var result initializeResult
	if json.Unmarshal(initialized, &result) != nil {
		return serverInfo{}
	}
	return result.ServerInfo
}

func titleOf(info serverInfo, serverName string) string {
	title := CleanText(info.Title)
	if title == "" || title == serverName || title == info.Name {
		return ""
	}
	return info.Title
}

// CleanText replaces control characters by spaces and collapses the runs of spaces of a text from a server.
func CleanText(text string) string {
	spaced := strings.Map(func(char rune) rune {
		if unicode.IsControl(char) {
			return ' '
		}
		return char
	}, text)
	return strings.Join(strings.Fields(spaced), " ")
}
