package mcpregistry

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpweight"
)

const (
	maskedValue = "***"
	journalSize = 1 << 10
)

func recordProbe(stored *mcp.Record, result mcpweight.Result, secrets []string) {
	stored.Cause, stored.Journal = "", ""
	if !result.Measured {
		stored.Status = mcp.StatusFailed
		stored.Cause = string(result.Cause)
		stored.Journal = lastLine(journalOf(result.Stderr, secrets))
		return
	}
	stored.Status = mcp.StatusConnected
	stored.Weight = &mcp.Weight{Tools: result.Tools, Bytes: result.Bytes, Tokens: result.Tokens}
	stored.Description = fitText(result.Description, secrets)
	stored.Display = displayOf(result, secrets)
	stored.Tools = toolsOf(result.ToolInfos, secrets)
}

func displayOf(result mcpweight.Result, secrets []string) *mcp.Display {
	display := mcp.Display{Name: fitText(result.Title, secrets), Icon: result.Icon}
	if display == (mcp.Display{}) {
		return nil
	}
	return &display
}

func toolsOf(infos []mcp.ToolInfo, secrets []string) []mcp.ToolInfo {
	if len(infos) == 0 {
		return nil
	}
	tools := make([]mcp.ToolInfo, 0, len(infos))
	for _, info := range infos {
		tools = append(tools, mcp.ToolInfo{Name: info.Name, Description: fitText(info.Description, secrets), Icon: info.Icon})
	}
	return tools
}

func fitText(text string, secrets []string) string {
	return cutRunes(mcpweight.CleanText(maskValues(text, secrets)), mcpweight.MaxTextRunes)
}

func cutRunes(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit])
}

func journalOf(output string, secrets []string) string {
	return tailBytes(maskValues(output, secrets), journalSize)
}

func secretsOf(server mcp.Server) []string {
	secrets := slices.Collect(maps.Values(server.Env))
	for _, value := range server.Headers {
		secrets = append(secrets, value)
		if _, credential, found := strings.Cut(value, " "); found {
			secrets = append(secrets, strings.TrimSpace(credential))
		}
	}
	return secrets
}

func maskValues(output string, secrets []string) string {
	for _, secret := range longestFirst(secrets) {
		if secret != "" {
			output = strings.ReplaceAll(output, secret, maskedValue)
		}
	}
	return output
}

func longestFirst(secrets []string) []string {
	return slices.SortedFunc(slices.Values(secrets), func(left, right string) int {
		return cmp.Or(cmp.Compare(len(right), len(left)), strings.Compare(left, right))
	})
}

func tailBytes(output string, limit int) string {
	if len(output) <= limit {
		return output
	}
	start := len(output) - limit
	for start < len(output) && !utf8.RuneStart(output[start]) {
		start++
	}
	return output[start:]
}

func lastLine(output string) string {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
