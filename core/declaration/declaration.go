// Package declaration reads the backend declarations registered in contracts.Default, by backend kind.
package declaration

import (
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// Error reports a backend declaration that fails Validate at startup.
type Error struct {
	Backend string
	Err     error
}

func (e *Error) Error() string {
	return fmt.Sprintf("backend %s: declaration: %v", e.Backend, e.Err)
}

func (e *Error) Unwrap() error {
	return e.Err
}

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
			return &Error{Backend: backends[index].Manifest.Kind, Err: err}
		}
	}
	return nil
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
