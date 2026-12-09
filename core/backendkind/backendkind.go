// Package backendkind names the backend kinds the core knows and reads their declarations from contracts.Default.
package backendkind

import (
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	// Claude is the kind of the claude backend.
	Claude = "claude"
	// Codex is the kind of the codex backend.
	Codex = "codex"
	// Cursor is the kind of the cursor backend.
	Cursor = "cursor"
	// Grok is the kind of the grok backend.
	Grok = "grok"
)

// DeclarationError reports a backend declaration that fails Validate at startup.
type DeclarationError struct {
	Backend string
	Err     error
}

func (e *DeclarationError) Error() string {
	return fmt.Sprintf("backend %s: declaration: %v", e.Backend, e.Err)
}

func (e *DeclarationError) Unwrap() error {
	return e.Err
}

// Declaration returns the declaration of the backend of the given kind, when it has one.
func Declaration(kind string) (*contracts.BackendDeclaration, bool) {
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
			return &DeclarationError{Backend: backends[index].Manifest.Kind, Err: err}
		}
	}
	return nil
}

// Gateway returns the gateway environment of the backend of the given kind, when it declares one.
func Gateway(kind string) (contracts.GatewayEnv, bool) {
	declaration, ok := Declaration(kind)
	if !ok || declaration.Gateway.BaseURLEnv == "" {
		return contracts.GatewayEnv{}, false
	}
	return declaration.Gateway, true
}

// HomeEnv returns the environment variable that points a backend at its profile folder.
func HomeEnv(kind string) (string, error) {
	declaration, ok := Declaration(kind)
	if !ok || declaration.Home.Env == "" {
		return "", fmt.Errorf("backend %q: %w", kind, contracts.ErrNoProfileHome)
	}
	return declaration.Home.Env, nil
}

// ProfileEnv returns the environment that runs a backend of the given kind in the profile folder dir.
func ProfileEnv(kind, dir string) (map[string]string, error) {
	declaration, ok := Declaration(kind)
	if !ok {
		return nil, fmt.Errorf("backend %q: %w", kind, contracts.ErrNoProfileHome)
	}
	return declaration.ProfileEnv(dir)
}
