package agent

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/redact"
)

const mcpProfilesFile = "mcp-profiles.json"

// RoleWorker is the delegation role of a session a lead spawned. It is the only role known when a session is provisioned: a lead is recognised later, once its workers report.
const RoleWorker = "worker"

// AssignableRoles lists the roles the provisioning assigns. They are the only keys an mcp-profiles.json may hold.
func AssignableRoles() []string {
	return []string{RoleWorker}
}

// DelegationRole is the role of a session given the name of the session that spawned it: RoleWorker for a session a lead spawned, empty for a top-level session.
func DelegationRole(parent string) string {
	if parent == "" {
		return ""
	}
	return RoleWorker
}

// MCPSelection is the set of MCP servers a session keeps for its role.
type MCPSelection struct {
	Role         string
	Applied      bool
	Kept         []string
	Dropped      []string
	Servers      []MCPServer
	SelfToolsOff bool
}

// UnknownProfileServerError reports a profile that names a server the MCP registry does not declare.
type UnknownProfileServerError struct {
	Role   string
	Server string
}

func (e *UnknownProfileServerError) Error() string {
	return fmt.Sprintf("%s: role %q names MCP server %q, which the MCP registry does not declare", mcpProfilesFile, e.Role, e.Server)
}

// ErrMCPSourceMissing reports an agent provisioned without the MCP registry it reads its servers from, a wiring fault rather than an empty registry.
var ErrMCPSourceMissing = errors.New("the agent has no MCP registry source")

// UnassignableRoleError reports a role the provisioning never assigns. InProfile tells whether the role is a key of mcp-profiles.json, the file being wrong, or the role asked for by a caller such as mcp weight.
type UnassignableRoleError struct {
	Role      string
	InProfile bool
}

func (e *UnassignableRoleError) Error() string {
	if e.InProfile {
		return fmt.Sprintf("%s: role %q is not assignable, accepted roles: %s", mcpProfilesFile, e.Role, clitext.Choices(AssignableRoles()).Text(i18n.English))
	}
	return fmt.Sprintf("role %q is not assignable, accepted roles: %s", e.Role, clitext.Choices(AssignableRoles()).Text(i18n.English))
}

// NullProfileEntryError reports a role whose entry in mcp-profiles.json is null instead of a list of server names.
type NullProfileEntryError struct {
	Role string
}

func (e *NullProfileEntryError) Error() string {
	return fmt.Sprintf("%s: the entry of role %q is null, want a list of server names", mcpProfilesFile, e.Role)
}

// EmptyProfileServerError reports a profile that lists a server by an empty name, written as null, as an empty string or as blanks.
type EmptyProfileServerError struct {
	Role string
}

func (e *EmptyProfileServerError) Error() string {
	return fmt.Sprintf("%s: role %q names a server with an empty name", mcpProfilesFile, e.Role)
}

// SelectMCP returns the servers of the daemon's MCP registry that a session of the given role keeps, enabled ones only.
func (a Agent) SelectMCP(role string) (MCPSelection, error) {
	if err := checkRole(role); err != nil {
		return MCPSelection{}, err
	}
	declared, err := a.registeredServers()
	if err != nil {
		return MCPSelection{}, err
	}
	return a.selectFrom(role, declared)
}

// SelectMCPFrom is SelectMCP over the registry already read as declared, so a caller that reports the registry selects from that same reading.
func (a Agent) SelectMCPFrom(role string, declared []MCPServer) (MCPSelection, error) {
	if err := checkRole(role); err != nil {
		return MCPSelection{}, err
	}
	return a.selectFrom(role, declared)
}

func checkRole(role string) error {
	if role != "" && !slices.Contains(AssignableRoles(), role) {
		return &UnassignableRoleError{Role: role}
	}
	return nil
}

func (a Agent) selectFrom(role string, declared []MCPServer) (MCPSelection, error) {
	selection, err := a.selectServers(role, declared)
	selection.SelfToolsOff = a.SelfToolsOff
	return selection, err
}

func (a Agent) selectServers(role string, declared []MCPServer) (MCPSelection, error) {
	profiles, err := a.readMCPProfiles()
	if err != nil {
		return MCPSelection{}, err
	}
	sorted := sortedByName(declared)
	keep, applied := profiles[role]
	if role == "" || !applied {
		return selectionOf(role, false, enabledServers(sorted), nil), nil
	}
	return filterMCP(role, sorted, keep)
}

func (a Agent) registeredServers() ([]MCPServer, error) {
	if a.MCPSource == nil {
		return nil, ErrMCPSourceMissing
	}
	servers, err := a.MCPSource()
	if err != nil {
		return nil, fmt.Errorf("read the MCP registry: %w", err)
	}
	return servers, nil
}

func sortedByName(servers []MCPServer) []MCPServer {
	sorted := slices.Clone(servers)
	slices.SortFunc(sorted, func(left, right MCPServer) int {
		return strings.Compare(left.Name, right.Name)
	})
	return sorted
}

func (a Agent) readMCPProfiles() (map[string][]string, error) {
	if a.Home == "" {
		return make(map[string][]string), nil
	}
	raw, err := os.ReadFile(filepath.Join(a.Home, mcpProfilesFile))
	if errors.Is(err, os.ErrNotExist) {
		return make(map[string][]string), nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", mcpProfilesFile, err)
	}
	var profiles map[string][]string
	if err := json.Unmarshal(raw, &profiles); err != nil {
		return nil, fmt.Errorf("parse %s: %w", mcpProfilesFile, redact.JSONError(err))
	}
	for _, role := range slices.Sorted(maps.Keys(profiles)) {
		if !slices.Contains(AssignableRoles(), role) {
			return nil, &UnassignableRoleError{Role: role, InProfile: true}
		}
		if profiles[role] == nil {
			return nil, &NullProfileEntryError{Role: role}
		}
		if slices.ContainsFunc(profiles[role], isBlankServerName) {
			return nil, &EmptyProfileServerError{Role: role}
		}
	}
	return profiles, nil
}

func isBlankServerName(name string) bool {
	return strings.TrimSpace(name) == ""
}

func filterMCP(role string, declared []MCPServer, keep []string) (MCPSelection, error) {
	known := make(map[string]bool, len(declared))
	for idx := range declared {
		known[declared[idx].Name] = true
	}
	for _, name := range keep {
		if !known[name] {
			return MCPSelection{}, &UnknownProfileServerError{Role: role, Server: name}
		}
	}
	enabled := enabledServers(declared)
	var wanted []MCPServer
	for idx := range enabled {
		if slices.Contains(keep, enabled[idx].Name) {
			wanted = append(wanted, enabled[idx])
		}
	}
	return selectionOf(role, true, enabled, wanted), nil
}

func enabledServers(declared []MCPServer) []MCPServer {
	var enabled []MCPServer
	for idx := range declared {
		if !declared[idx].Disabled && !declared[idx].Unused {
			enabled = append(enabled, declared[idx])
		}
	}
	return enabled
}

func selectionOf(role string, applied bool, enabled, kept []MCPServer) MCPSelection {
	if !applied {
		kept = enabled
	}
	selection := MCPSelection{Role: role, Applied: applied, Servers: kept}
	for idx := range enabled {
		if slices.ContainsFunc(kept, func(server MCPServer) bool { return server.Name == enabled[idx].Name }) {
			selection.Kept = append(selection.Kept, enabled[idx].Name)
			continue
		}
		selection.Dropped = append(selection.Dropped, enabled[idx].Name)
	}
	return selection
}

func encodeJSON(value any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(value); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
