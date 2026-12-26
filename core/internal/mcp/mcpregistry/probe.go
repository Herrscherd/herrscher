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
	stored.Cause, stored.Journal, stored.Description = "", "", ""
	if result.Measured {
		stored.Status = mcp.StatusConnected
		stored.Weight = &mcp.Weight{Tools: result.Tools, Bytes: result.Bytes, Tokens: result.Tokens, ToolNames: result.ToolNames}
		stored.Description = result.Description
		return
	}
	stored.Status = mcp.StatusFailed
	stored.Cause = string(result.Cause)
	stored.Journal = lastLine(journalOf(result.Stderr, env))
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
