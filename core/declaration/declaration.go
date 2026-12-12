// Package declaration reads the backend declarations registered in contracts.Default, by backend kind.
package declaration

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// Error reports a plugin declaration that fails Validate at startup.
type Error struct {
	Plugin string
	Err    error
}

func (e *Error) Error() string {
	return fmt.Sprintf("plugin %s: declaration: %v", e.Plugin, e.Err)
}

func (e *Error) Unwrap() error {
	return e.Err
}

// ErrUpstreamConflict reports two backends that declare the same key pool with different upstreams, so its keys have no single place to go.
var ErrUpstreamConflict = errors.New("key pool declared with two different upstreams")

// Of returns the declaration of the backend of the given kind, when it has one.
func Of(kind string) (*contracts.BackendDeclaration, bool) {
	backends := contracts.Default.Backends()
	for index := range backends {
		if backends[index].Manifest.Kind == kind && backends[index].Declaration != nil {
			return backends[index].Declaration, true
		}
	}
	return nil, false
}

// ValidateDeclarations checks every registered backend declaration, and reports the first that is invalid.
func ValidateDeclarations() error {
	backends := contracts.Default.Backends()
	for index := range backends {
		declaration := backends[index].Declaration
		if declaration == nil {
			continue
		}
		if err := declaration.Validate(); err != nil {
			return &Error{Plugin: backends[index].Manifest.Kind, Err: err}
		}
		if upstream, opened := Upstream(declaration.Gateway.Provider); opened && declaration.Upstream.BaseURL != "" && declaration.Upstream != upstream {
			return &Error{Plugin: backends[index].Manifest.Kind, Err: ErrUpstreamConflict}
		}
	}
	return nil
}

// All returns the declarations of the registered backends, in registration order.
func All() []*contracts.BackendDeclaration {
	var all []*contracts.BackendDeclaration
	backends := contracts.Default.Backends()
	for index := range backends {
		if backends[index].Declaration != nil {
			all = append(all, backends[index].Declaration)
		}
	}
	return all
}

// Upstream returns the service the named key pool reaches, when a backend declares one.
func Upstream(provider string) (contracts.UpstreamDeclaration, bool) {
	if provider == "" {
		return contracts.UpstreamDeclaration{}, false
	}
	for _, decl := range All() {
		if decl.Gateway.Provider == provider && decl.Upstream.BaseURL != "" {
			return decl.Upstream, true
		}
	}
	return contracts.UpstreamDeclaration{}, false
}

// UpstreamOf returns the service the backend of the given kind reaches, when it declares one.
func UpstreamOf(kind string) (contracts.UpstreamDeclaration, bool) {
	decl, ok := Of(kind)
	if !ok || decl.Upstream.BaseURL == "" {
		return contracts.UpstreamDeclaration{}, false
	}
	return decl.Upstream, true
}

// ContextWindow returns the context window the backend of the given kind declares, whatever the case of kind.
func ContextWindow(kind string) (int, bool) {
	decl, ok := Of(strings.ToLower(kind))
	if !ok || decl.ContextWindow == 0 {
		return 0, false
	}
	return decl.ContextWindow, true
}

// ApprovalAliases returns the names the backends declare for a tool in the approval rules, deduplicated.
func ApprovalAliases(tool string) []string {
	var aliases []string
	for _, decl := range All() {
		if alias, ok := decl.Approval[tool]; ok && !slices.Contains(aliases, alias) {
			aliases = append(aliases, alias)
		}
	}
	return aliases
}

// UnpricedModels lists the model names the backends declare without a price.
func UnpricedModels() map[string]bool {
	unpriced := make(map[string]bool)
	for _, decl := range All() {
		for _, model := range decl.Usage.Unpriced {
			unpriced[model] = true
		}
	}
	return unpriced
}

// MCPConfig returns the format of the MCP configuration files with the given extension, when a backend declares one.
func MCPConfig(extension string) (contracts.MCPConfigFormat, bool) {
	for _, decl := range All() {
		if decl.MCPConfig != nil && extension != "" && decl.MCPConfig.Extension() == extension {
			return decl.MCPConfig, true
		}
	}
	return nil, false
}

// SkillsDirs lists the directories the registered backends load skills from, deduplicated.
func SkillsDirs() []string {
	var dirs []string
	for _, decl := range All() {
		if decl.SkillsDir != "" && !slices.Contains(dirs, decl.SkillsDir) {
			dirs = append(dirs, decl.SkillsDir)
		}
	}
	return dirs
}

// Keybindings lists the key bindings files the registered backends declare, in registration order.
func Keybindings() []contracts.KeybindingsDeclaration {
	var declared []contracts.KeybindingsDeclaration
	for _, decl := range All() {
		if decl.Keybindings.Path != "" {
			declared = append(declared, decl.Keybindings)
		}
	}
	return declared
}

// Kinds lists the kinds of the registered backends whose declaration keeps keep, in registration order.
func Kinds(keep func(*contracts.BackendDeclaration) bool) []string {
	var kinds []string
	backends := contracts.Default.Backends()
	for index := range backends {
		if backends[index].Declaration != nil && keep(backends[index].Declaration) {
			kinds = append(kinds, backends[index].Manifest.Kind)
		}
	}
	return kinds
}

// Route returns the gateway preparer of the backend of the given kind, when its CLI needs files to reach a gateway.
func Route(kind string) (contracts.GatewayPreparer, bool) {
	decl, ok := Of(kind)
	if !ok || decl.Route == nil {
		return nil, false
	}
	return decl.Route, true
}

// Token returns the token declaration of the backend of the given kind, when it holds a token in the vault.
func Token(kind string) (contracts.TokenDeclaration, bool) {
	decl, ok := Of(kind)
	if !ok || decl.Token.Env == "" {
		return contracts.TokenDeclaration{}, false
	}
	return decl.Token, true
}

// SessionMCPEnv returns the variable through which the backend of the given kind takes the path of the session's own MCP configuration, when its CLI reads one.
func SessionMCPEnv(kind string) (string, bool) {
	decl, ok := Of(kind)
	if !ok || decl.SessionMCPEnv == "" {
		return "", false
	}
	return decl.SessionMCPEnv, true
}

// Workspace returns the workspace preparer of the backend of the given kind, when it writes files its CLI reads from a session folder.
func Workspace(kind string) (contracts.WorkspacePreparer, bool) {
	decl, ok := Of(kind)
	if !ok || decl.Workspace == nil {
		return nil, false
	}
	return decl.Workspace, true
}

// HasTranscripts reports whether the backend declares where its CLI writes transcripts.
func HasTranscripts(decl *contracts.BackendDeclaration) bool {
	return decl.Transcripts != nil
}

// Resumable reports whether the backend of the given kind resumes a session from its token.
func Resumable(kind string) bool {
	decl, ok := Of(kind)
	return ok && decl.Resumable
}

// Gateway returns the gateway environment of the backend of the given kind, when it declares one.
func Gateway(kind string) (contracts.GatewayEnv, bool) {
	decl, ok := Of(kind)
	if !ok || decl.Gateway.BaseURLEnv == "" {
		return contracts.GatewayEnv{}, false
	}
	return decl.Gateway, true
}

// HomeEnv returns the environment variable that points a backend at its profile folder.
func HomeEnv(kind string) (string, error) {
	decl, ok := Of(kind)
	if !ok || decl.Home.Env == "" {
		return "", fmt.Errorf("backend %q: %w", kind, contracts.ErrNoProfileHome)
	}
	return decl.Home.Env, nil
}

// ProfileEnv returns the environment that runs a backend of the given kind in the profile folder dir.
func ProfileEnv(kind, dir string) (map[string]string, error) {
	decl, ok := Of(kind)
	if !ok {
		return nil, fmt.Errorf("backend %q: %w", kind, contracts.ErrNoProfileHome)
	}
	return decl.ProfileEnv(dir)
}

// ProfileKinds lists the kinds of the registered backends that keep a profile home.
func ProfileKinds() []string {
	return Kinds(func(decl *contracts.BackendDeclaration) bool { return decl.Home.Env != "" })
}
