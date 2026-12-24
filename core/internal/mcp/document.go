package mcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher/core/internal/redact"
)

var (
	// ErrEmptyServerName is returned when an mcp.json entry has an empty server name.
	ErrEmptyServerName = errors.New("empty MCP server name in mcp.json")
	// ErrMissingCommand is returned when an mcp.json entry has no command to launch.
	ErrMissingCommand = errors.New("missing command for MCP server")
)

type document struct {
	MCPServers map[string]documentEntry `json:"mcpServers"`
}

type documentEntry struct {
	Type    string            `json:"type"`
	URL     string            `json:"url"`
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env"`
}

// ParseServers reads the servers of an mcp.json document sorted by name, refusing those the registry cannot keep.
func ParseServers(raw []byte) ([]Server, error) {
	var read document
	if err := json.Unmarshal(raw, &read); err != nil {
		return nil, fmt.Errorf("parse mcp.json: %w", redact.JSONError(err))
	}
	servers := make([]Server, 0, len(read.MCPServers))
	for _, name := range slices.Sorted(maps.Keys(read.MCPServers)) {
		entry := read.MCPServers[name]
		server := Server{Name: name, Type: entry.Type, URL: entry.URL, Command: entry.Command, Args: entry.Args, Env: entry.Env}
		if err := checkNames(server); err != nil {
			return nil, err
		}
		if err := checkCommand(server); err != nil {
			return nil, err
		}
		servers = append(servers, server)
	}
	return servers, nil
}

func checkNames(server Server) error {
	if strings.TrimSpace(server.Name) == "" {
		return ErrEmptyServerName
	}
	if !ValidName(server.Name) {
		return &InvalidNameError{Name: server.Name}
	}
	for _, key := range slices.Sorted(maps.Keys(server.Env)) {
		if err := CheckEnvKey(server.Name, key); err != nil {
			return err
		}
	}
	return nil
}

func checkCommand(server Server) error {
	runsLocally := server.Type == "" || server.Type == TransportStdio
	if runsLocally && strings.TrimSpace(server.Command) == "" {
		return fmt.Errorf("%w %q", ErrMissingCommand, server.Name)
	}
	return nil
}
