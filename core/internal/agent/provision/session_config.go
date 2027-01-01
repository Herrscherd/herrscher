package provision

import (
	"context"
	"maps"
	"os"
	"path/filepath"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
	"github.com/Herrscherd/herrscher/internal/localname"
)

const (
	sessionConfigFile = "mcp.json"
	sessionConfigMode = 0o600
	sessionConfigDir  = 0o700
)

// ErrSessionName is returned for a session whose name cannot name the folder of its MCP configuration.
var ErrSessionName = localized.NewSentinel(clitext.MCPErrSessionName, "herrscher: the session name must be one path segment to name its MCP configuration file: rename the session")

// SessionConfig is the MCP configuration file of one session and the variable its backend reads the path from. The zero value is a session without such a file.
type SessionConfig struct {
	variable string
	path     string
}

// Into returns env with the path of the file, or env itself when the session has none.
func (c SessionConfig) Into(env map[string]string) map[string]string {
	if c.path == "" {
		return env
	}
	withPath := make(map[string]string, len(env)+1)
	maps.Copy(withPath, env)
	withPath[c.variable] = c.path
	return withPath
}

// SessionConfigs writes under Dir the MCP configuration files of the sessions, from the servers Source gives.
type SessionConfigs struct {
	Dir    string
	Source SourceOf
}

// Write writes the file of the session scope names, for a backend of kind that reads one. The file is removed once ctx ends.
func (c SessionConfigs) Write(ctx context.Context, kind string, scope Scope) (SessionConfig, error) {
	variable, declared := declaration.SessionMCPEnv(kind)
	if !declared {
		return SessionConfig{}, nil
	}
	if !isSingleSegment(scope.Session) {
		return SessionConfig{}, ErrSessionName
	}
	dir := filepath.Join(c.Dir, scope.Session)
	if err := os.RemoveAll(dir); err != nil {
		return SessionConfig{}, err
	}
	servers, err := c.Source(ctx, scope)()
	if err != nil {
		return SessionConfig{}, err
	}
	body, err := agent.SessionMCPConfig(servers, agent.SelfBin())
	if err != nil || body == nil {
		return SessionConfig{}, err
	}
	path, err := writeSessionConfig(dir, body)
	if err != nil {
		return SessionConfig{}, err
	}
	context.AfterFunc(ctx, func() { obs.LogCleanup(os.RemoveAll(dir)) })
	return SessionConfig{variable: variable, path: path}, nil
}

func isSingleSegment(name string) bool {
	return name != "." && localname.Check(name) == nil && filepath.Base(name) == name
}

func writeSessionConfig(dir string, body []byte) (string, error) {
	if err := os.MkdirAll(dir, sessionConfigDir); err != nil {
		return "", err
	}
	path := filepath.Join(dir, sessionConfigFile)
	if err := atomicfile.Write(path, body, sessionConfigMode); err != nil {
		return "", err
	}
	return path, nil
}
