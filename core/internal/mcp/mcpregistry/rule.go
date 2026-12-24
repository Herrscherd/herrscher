package mcpregistry

import (
	"errors"
	"maps"

	"github.com/Herrscherd/herrscher/core/internal/mcp"
)

// SetToolRule records what herrscher does with one tool of the server and returns the server as it is then.
func (r *Registry) SetToolRule(name, tool, word string) (mcp.Record, error) {
	if name == "" {
		return mcp.Record{}, refuse(RefusedNoName, name)
	}
	if tool == "" {
		return mcp.Record{}, refuse(RefusedNoTool, name)
	}
	if !mcp.ValidToolName(tool) {
		return mcp.Record{}, refuseFor(mcp.ErrInvalidTool, RefusedTool, tool)
	}
	rule, ok := mcp.ParseToolRule(word)
	if !ok {
		return mcp.Record{}, refuseFor(mcp.ErrInvalidToolRule, RefusedToolRule, word)
	}
	return r.update(name, func(server *mcp.Record) {
		rules := maps.Clone(server.ToolRules)
		if rules == nil {
			rules = make(map[string]mcp.ToolRule, 1)
		}
		rules[tool] = rule
		server.ToolRules = rules
	})
}

func (r *Registry) update(name string, change func(*mcp.Record)) (mcp.Record, error) {
	record, err := r.needs.Store.UpdateMCPServer(name, change)
	return record, namingUnknown(err, name)
}

func namingUnknown(err error, name string) error {
	if errors.Is(err, mcp.ErrUnknownServer) {
		return unknownServer(name)
	}
	return err
}
