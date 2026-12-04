package agent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os/exec"
	"strings"
)

const backendCodex = "codex"

const (
	claudeMCPFile = ".mcp.json"
	cursorMCPFile = ".cursor/mcp.json"
	codexMCPFile  = ".codex/config.toml"
	footprintFile = ".herrscher/mcp-footprint.json"
)

// TrackedFileError reports a provider configuration file that git tracks in the worktree. It is never rewritten, since a
// regeneration would change a file the repository owns.
type TrackedFileError struct {
	Path string
}

func (e *TrackedFileError) Error() string {
	return e.Path + " is tracked by git, refusing to regenerate it"
}

// HandEditedError reports a provider configuration file changed by hand since the last generation, which it would overwrite.
type HandEditedError struct {
	Path string
}

func (e *HandEditedError) Error() string {
	return e.Path + " was edited since the last generation, refusing to overwrite it"
}

type providerFile struct {
	rel     string
	content []byte
}

func renderMCPDocument(servers []MCPServer) ([]byte, error) {
	return renderProviderDocument(servers, true)
}

func renderProviderDocument(servers []MCPServer, typed bool) ([]byte, error) {
	document := mcpDocument{MCPServers: make(map[string]mcpServerEntry, len(servers))}
	for idx := range servers {
		document.MCPServers[servers[idx].Name] = providerEntry(servers[idx], typed)
	}
	return encodeJSON(document)
}

func providerEntry(server MCPServer, typed bool) mcpServerEntry {
	entry := mcpServerEntry{Env: server.Env}
	if server.Stdio() {
		entry.Command, entry.Args = server.Command, server.Args
	} else {
		entry.URL = server.URL
	}
	if typed {
		entry.Type = server.Transport()
	}
	return entry
}

func (a Agent) providerFiles(selection MCPSelection, worktreePath string) ([]providerFile, error) {
	claude, err := renderProviderDocument(selection.Servers, true)
	if err != nil {
		return nil, fmt.Errorf("render %s: %w", claudeMCPFile, err)
	}
	cursor, err := renderProviderDocument(selection.Servers, false)
	if err != nil {
		return nil, fmt.Errorf("render %s: %w", cursorMCPFile, err)
	}
	codexServers, err := a.codexServers(selection.Servers)
	if err != nil {
		return nil, err
	}
	return []providerFile{
		{rel: claudeMCPFile, content: []byte(substituteToken(claude, worktreePath))},
		{rel: cursorMCPFile, content: []byte(substituteToken(cursor, worktreePath))},
		{rel: codexMCPFile, content: renderCodexMCP(codexServers, worktreePath)},
	}, nil
}

func substituteToken(document []byte, worktreePath string) string {
	return strings.ReplaceAll(string(document), worktreeToken, jsonStringInner(worktreePath))
}

func (a Agent) codexServers(servers []MCPServer) ([]MCPServer, error) {
	var stdio []MCPServer
	for idx := range servers {
		if servers[idx].Stdio() {
			stdio = append(stdio, servers[idx])
			continue
		}
		if a.Backend == backendCodex {
			return nil, &UnsupportedMCPTransportError{Provider: "Codex", Server: servers[idx].Name, Transport: servers[idx].Transport()}
		}
	}
	return stdio, nil
}

func (a Agent) refuseTrackedFiles(ctx context.Context, worktree string) error {
	if !isWorkTree(ctx, worktree) {
		return nil
	}
	listing := exec.CommandContext(ctx, "git", "ls-files", "--", claudeMCPFile, cursorMCPFile, codexMCPFile)
	listing.Dir = worktree
	out, err := listing.Output()
	if err != nil {
		return fmt.Errorf("list tracked files: %w", err)
	}
	for _, path := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if path != "" {
			return &TrackedFileError{Path: path}
		}
	}
	return nil
}

func checkFootprints(home homeFS, files []providerFile) error {
	recorded, err := readFootprints(home)
	if err != nil {
		return err
	}
	for idx := range files {
		current, err := home.read(files[idx].rel)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("read %s: %w", files[idx].rel, err)
		}
		if footprintOf(current) != recorded[files[idx].rel] {
			return &HandEditedError{Path: files[idx].rel}
		}
	}
	return nil
}

func readFootprints(home homeFS) (map[string]string, error) {
	raw, err := home.read(footprintFile)
	if errors.Is(err, fs.ErrNotExist) {
		return make(map[string]string), nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", footprintFile, err)
	}
	var recorded map[string]string
	if err := json.Unmarshal(raw, &recorded); err != nil {
		return nil, fmt.Errorf("parse %s: %w", footprintFile, err)
	}
	return recorded, nil
}

func writeProviderFiles(home homeFS, files []providerFile) error {
	recorded := make(map[string]string, len(files))
	for idx := range files {
		if err := writeOwnerOnly(home, files[idx].rel, files[idx].content); err != nil {
			return err
		}
		recorded[files[idx].rel] = footprintOf(files[idx].content)
	}
	raw, err := encodeJSON(recorded)
	if err != nil {
		return fmt.Errorf("render %s: %w", footprintFile, err)
	}
	return writeOwnerOnly(home, footprintFile, raw)
}

func footprintOf(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}
