package mcpregistry

import (
	"strings"
	"unicode/utf8"

	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpweight"
)

const (
	maskedValue = "***"
	journalSize = 1 << 10
)

func recordProbe(stored *mcp.Record, result mcpweight.Result, env map[string]string) {
	stored.Cause, stored.Journal = "", ""
	if !result.Measured {
		stored.Status = mcp.StatusFailed
		stored.Cause = string(result.Cause)
		stored.Journal = lastLine(journalOf(result.Stderr, env))
		return
	}
	stored.Status = mcp.StatusConnected
	stored.Weight = &mcp.Weight{Tools: result.Tools, Bytes: result.Bytes, Tokens: result.Tokens}
	stored.Description = fitText(result.Description, env)
	stored.Display = displayOf(result, env)
	stored.Tools = toolsOf(result.ToolInfos, env)
}

func displayOf(result mcpweight.Result, env map[string]string) *mcp.Display {
	display := mcp.Display{Name: fitText(result.Title, env), Icon: result.Icon}
	if display == (mcp.Display{}) {
		return nil
	}
	return &display
}

func toolsOf(infos []mcp.ToolInfo, env map[string]string) []mcp.ToolInfo {
	if len(infos) == 0 {
		return nil
	}
	tools := make([]mcp.ToolInfo, 0, len(infos))
	for _, info := range infos {
		tools = append(tools, mcp.ToolInfo{Name: info.Name, Description: fitText(info.Description, env), Icon: info.Icon})
	}
	return tools
}

func fitText(text string, env map[string]string) string {
	return cutRunes(mcpweight.CleanText(maskValues(text, env)), mcpweight.MaxTextRunes)
}

func cutRunes(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit])
}

func journalOf(output string, env map[string]string) string {
	return tailBytes(maskValues(output, env), journalSize)
}

func maskValues(output string, env map[string]string) string {
	for _, value := range env {
		if value != "" {
			output = strings.ReplaceAll(output, value, maskedValue)
		}
	}
	return output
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
