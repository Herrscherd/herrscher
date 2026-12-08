package agent

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher/core/gitenv"
)

const backendCodex = "codex"

const (
	claudeMCPFile = ".mcp.json"
	cursorMCPFile = ".cursor/mcp.json"
	codexMCPFile  = ".codex/config.toml"
	footprintFile = ".herrscher/mcp-footprint.json"
	settingsRel   = ".claude/settings.json"
)

// TrackedFileError reports a provider configuration file that git tracks in the worktree, which is never rewritten.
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

// FootprintFormatError reports a footprint file that is not in the validated and pending form, which Herrscher refuses rather than migrates.
type FootprintFormatError struct {
	Path string
}

func (e *FootprintFormatError) Error() string {
	return e.Path + " has an incompatible format, remove it to start again"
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
		entry.Headers = server.Headers
	}
	if typed {
		entry.Type = server.Transport()
	}
	return entry
}

func (a Agent) providerFiles(selection MCPSelection, worktreePath string) ([]providerFile, error) {
	claude, err := renderProviderDocument(withoutOAuth(selection.Servers), true)
	if err != nil {
		return nil, fmt.Errorf("render %s: %w", claudeMCPFile, err)
	}
	cursor, err := renderProviderDocument(relayServers(selection.Servers, SelfBin()), false)
	if err != nil {
		return nil, fmt.Errorf("render %s: %w", cursorMCPFile, err)
	}
	codexServers, err := a.codexServers(selection.Servers, SelfBin())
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

func (a Agent) codexServers(servers []MCPServer, herrscherBin string) ([]MCPServer, error) {
	var stdio []MCPServer
	for idx := range servers {
		if servers[idx].Stdio() {
			stdio = append(stdio, servers[idx])
			continue
		}
		if servers[idx].OAuth {
			if herrscherBin != "" {
				stdio = append(stdio, relayEntry(servers[idx], herrscherBin))
			}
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

// CheckProviderFiles refuses a worktree whose provider configuration files git tracks, or that holds one Herrscher did not write or that was edited since its last generation.
func CheckProviderFiles(ctx context.Context, worktree string) error {
	if err := refuseTrackedFiles(ctx, worktree); err != nil {
		return err
	}
	return withHome(worktree, func(home homeFS) error {
		return checkFootprints(home, providerRels(), nil)
	})
}

// RecordProviderFiles records the hashes of the provider files a worktree holds once their archive is extracted, so the footprint names only files that were written.
func RecordProviderFiles(worktree string) error {
	return withHome(worktree, func(home homeFS) error {
		recorded, err := readFootprints(home)
		if err != nil {
			return err
		}
		for _, rel := range providerRels() {
			content, err := home.read(rel)
			if errors.Is(err, fs.ErrNotExist) {
				delete(recorded.Validated, rel)
				continue
			}
			if err != nil {
				return fmt.Errorf("read %s: %w", rel, err)
			}
			recorded.Validated[rel] = footprintOf(content)
			delete(recorded.Pending, rel)
		}
		if len(recorded.Validated) == 0 && len(recorded.Pending) == 0 && recorded.Settings == nil {
			return home.remove(footprintFile)
		}
		return writeFootprints(home, recorded)
	})
}

// ProvisionMCP writes the provider files of the selected servers into a worktree that has no agent, and clears the ones it wrote before when no server is selected.
func ProvisionMCP(ctx context.Context, worktree string, selection MCPSelection) error {
	if len(selection.Servers) == 0 {
		return ClearMCP(ctx, worktree)
	}
	files, err := Agent{}.providerFiles(selection, worktree)
	if err != nil {
		return err
	}
	accepted, err := admitTrackedFiles(ctx, worktree, selection, files)
	if err != nil {
		return err
	}
	if err := EnsureGitExcludes(ctx, worktree); err != nil {
		return err
	}
	return withHome(worktree, func(home homeFS) error {
		if scratchErr := home.sweepScratch(); scratchErr != nil {
			return scratchErr
		}
		if footprintErr := checkFootprints(home, providerRels(), accepted); footprintErr != nil {
			return footprintErr
		}
		recorded, err := readFootprints(home)
		if err != nil {
			return err
		}
		if err := writeSettingsPlan(home, &recorded, sortedServerNames(withoutOAuth(selection.Servers)), nil); err != nil {
			return err
		}
		return writeProviderFiles(home, files, nil)
	})
}

// ClearMCP removes the provider files of a worktree that Herrscher wrote, and refuses what ProvisionMCP refuses.
func ClearMCP(ctx context.Context, worktree string) error {
	if err := refuseTrackedFiles(ctx, worktree); err != nil {
		return err
	}
	return withHome(worktree, clearProviderFiles)
}

func clearProviderFiles(home homeFS) error {
	if err := checkFootprints(home, providerRels(), nil); err != nil {
		return err
	}
	recorded, err := readFootprints(home)
	if err != nil {
		return err
	}
	drifted, err := clearManagedServers(home, &recorded)
	if err != nil {
		return err
	}
	for _, rel := range providerRels() {
		if err := home.remove(rel); err != nil {
			return fmt.Errorf("remove %s: %w", rel, err)
		}
		delete(recorded.Validated, rel)
		delete(recorded.Pending, rel)
	}
	if len(recorded.Validated) == 0 && len(recorded.Pending) == 0 && recorded.Settings == nil {
		if err := home.remove(footprintFile); err != nil {
			return err
		}
	} else if err := writeFootprints(home, recorded); err != nil {
		return err
	}
	if len(drifted) > 0 {
		return &SettingsDriftError{Path: settingsRel, Keys: drifted}
	}
	return nil
}

// IsTrackedFile reports whether git tracks the file at path, a file outside any git worktree not being tracked.
func IsTrackedFile(ctx context.Context, path string) (bool, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return false, fmt.Errorf("resolve %s: %w", path, err)
	}
	dir, name := filepath.Dir(abs), filepath.Base(abs)
	inside, err := isWorkTree(ctx, dir)
	if err != nil {
		return false, err
	}
	if !inside {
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
	listing := gitenv.Command(ctx, "ls-files", "-z", "--", ".")
	listing.Dir = dir
	return listing.Output()
}

func refuseTrackedFiles(ctx context.Context, worktree string) error {
	tracked, err := trackedProviderFiles(ctx, worktree)
	if err != nil {
		return err
	}
	if len(tracked) > 0 {
		return &TrackedFileError{Path: tracked[0].name}
	}
	return nil
}

func trackedProviderFiles(ctx context.Context, worktree string) ([]trackedFile, error) {
	inside, err := isWorkTree(ctx, worktree)
	if err != nil {
		return nil, err
	}
	if !inside {
		return nil, nil
	}
	listing := gitenv.Command(ctx, "ls-files", "--", trackedClaudeSpec, trackedCursorSpec, trackedCodexSpec)
	listing.Dir = worktree
	out, err := listing.Output()
	if err != nil {
		return nil, fmt.Errorf("list tracked files: %w", err)
	}
	listed := strings.Split(strings.TrimSpace(string(out)), "\n")
	var tracked []trackedFile
	for _, rel := range providerRels() {
		if idx := slices.IndexFunc(listed, func(path string) bool { return strings.EqualFold(path, rel) }); idx >= 0 {
			tracked = append(tracked, trackedFile{name: listed[idx], rel: rel})
		}
	}
	return tracked, nil
}

const (
	trackedClaudeSpec = ":(icase)" + claudeMCPFile
	trackedCursorSpec = ":(icase)" + cursorMCPFile
	trackedCodexSpec  = ":(icase)" + codexMCPFile
)

type footprints struct {
	Validated map[string]string  `json:"validated"`
	Pending   map[string]string  `json:"pending"`
	Settings  *settingsFootprint `json:"settings,omitempty"`
}

func newFootprints() footprints {
	return footprints{Validated: make(map[string]string), Pending: make(map[string]string)}
}

func (f footprints) pendingMatches(rel, hash string) bool {
	pending, known := f.Pending[rel]
	return known && pending == hash
}

func checkFootprints(home homeFS, rels []string, accepted map[string]string) error {
	recorded, err := readFootprints(home)
	if err != nil {
		return err
	}
	for _, rel := range rels {
		if err := checkFootprint(home, rel, recorded, accepted); err != nil {
			return err
		}
	}
	return nil
}

func checkFootprint(home homeFS, rel string, recorded footprints, accepted map[string]string) error {
	current, err := home.read(rel)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", rel, err)
	}
	hash := footprintOf(current)
	if answered, consented := accepted[rel]; consented {
		if hash != answered {
			return &HandEditedError{Path: rel}
		}
		return nil
	}
	footprint, known := recorded.Validated[rel]
	if known && hash == footprint || recorded.pendingMatches(rel, hash) {
		return nil
	}
	if !known {
		return &ForeignFileError{Path: rel}
	}
	return &HandEditedError{Path: rel}
}

func readFootprints(home homeFS) (footprints, error) {
	raw, err := home.read(footprintFile)
	if errors.Is(err, fs.ErrNotExist) {
		return newFootprints(), nil
	}
	if err != nil {
		return footprints{}, fmt.Errorf("read %s: %w", footprintFile, err)
	}
	recorded := newFootprints()
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&recorded); err != nil {
		return footprints{}, &FootprintFormatError{Path: footprintFile}
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return footprints{}, &FootprintFormatError{Path: footprintFile}
	}
	if recorded.Validated == nil {
		recorded.Validated = make(map[string]string)
	}
	if recorded.Pending == nil {
		recorded.Pending = make(map[string]string)
	}
	return recorded, nil
}

func writeProviderFiles(home homeFS, files []providerFile, beforeRename func(rel string) error) error {
	for idx := range files {
		if err := writeFootprinted(home, files[idx].rel, files[idx].content, beforeRename); err != nil {
			return err
		}
	}
	return nil
}

func writeFootprinted(home homeFS, rel string, content []byte, beforeRename func(rel string) error) error {
	recorded, err := readFootprints(home)
	if err != nil {
		return err
	}
	recorded.Pending[rel] = footprintOf(content)
	if err := writeFootprints(home, recorded); err != nil {
		return err
	}
	if beforeRename != nil {
		if err := beforeRename(rel); err != nil {
			return err
		}
	}
	if err := writeOwnerOnly(home, rel, content); err != nil {
		delete(recorded.Pending, rel)
		if retireErr := writeFootprints(home, recorded); retireErr != nil {
			return errors.Join(err, retireErr)
		}
		return err
	}
	recorded.Validated[rel] = recorded.Pending[rel]
	delete(recorded.Pending, rel)
	return writeFootprints(home, recorded)
}

func writeFootprints(home homeFS, recorded footprints) error {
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
