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
	"path/filepath"
	"slices"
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

// ForeignFileError reports a provider configuration file the worktree holds without any footprint of a generation, so it was not written by Herrscher and is never overwritten.
type ForeignFileError struct {
	Path string
}

func (e *ForeignFileError) Error() string {
	return e.Path + " exists and was not written by Herrscher, remove it or rename it"
}

type providerFile struct {
	rel     string
	content []byte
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

func providerRels() []string {
	return []string{claudeMCPFile, cursorMCPFile, codexMCPFile}
}

// CheckProviderFiles refuses a worktree whose provider configuration files git tracks, or that holds one Herrscher did not write or that was edited since its last generation. A remote worktree is checked where it lives, before the staged files are extracted over it.
func CheckProviderFiles(ctx context.Context, worktree string) error {
	if err := refuseTrackedFiles(ctx, worktree); err != nil {
		return err
	}
	return withHome(worktree, func(home homeFS) error {
		return checkFootprints(home, providerRels())
	})
}

// IsTrackedFile reports whether git tracks the file at path. A file outside any git worktree is not tracked.
func IsTrackedFile(ctx context.Context, path string) (bool, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return false, fmt.Errorf("resolve %s: %w", path, err)
	}
	dir, name := filepath.Dir(abs), filepath.Base(abs)
	if !isWorkTree(ctx, dir) {
		return false, nil
	}
	out, err := listTracked(ctx, dir)
	if err != nil {
		return false, fmt.Errorf("list tracked files: %w", err)
	}
	return slices.ContainsFunc(strings.Split(string(out), "\x00"), func(listed string) bool {
		return listed != "" && sameTrackedName(listed, name)
	}), nil
}

func listTracked(ctx context.Context, dir string) ([]byte, error) {
	listing := exec.CommandContext(ctx, "git", "ls-files", "-z", "--", ".")
	listing.Dir = dir
	return listing.Output()
}

func refuseTrackedFiles(ctx context.Context, worktree string) error {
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

func checkFootprints(home homeFS, rels []string) error {
	recorded, err := readFootprints(home)
	if err != nil {
		return err
	}
	for _, rel := range rels {
		current, err := home.read(rel)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("read %s: %w", rel, err)
		}
		footprint, known := recorded[rel]
		if !known {
			return &ForeignFileError{Path: rel}
		}
		if footprintOf(current) != footprint {
			return &HandEditedError{Path: rel}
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
	if recorded == nil {
		recorded = make(map[string]string)
	}
	return recorded, nil
}

func writeProviderFiles(home homeFS, files []providerFile) error {
	recorded, err := readFootprints(home)
	if err != nil {
		return err
	}
	for idx := range files {
		rel := files[idx].rel
		previous, known := recorded[rel]
		recorded[rel] = footprintOf(files[idx].content)
		if err := writeFootprints(home, recorded); err != nil {
			return err
		}
		if err := writeOwnerOnly(home, rel, files[idx].content); err != nil {
			restoreFootprint(recorded, rel, previous, known)
			return errors.Join(err, writeFootprints(home, recorded))
		}
	}
	return nil
}

func restoreFootprint(recorded map[string]string, rel, previous string, known bool) {
	if known {
		recorded[rel] = previous
		return
	}
	delete(recorded, rel)
}

func writeFootprints(home homeFS, recorded map[string]string) error {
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
