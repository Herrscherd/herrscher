package host

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"

	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	mcpSessionsDir  = "mcp-sessions"
	mcpSessionFile  = "mcp.json"
	mcpSessionMode  = 0o600
	mcpSessionDirOK = 0o700
)

var errMCPSessionName = errors.New("herrscher: the session name must be one path segment to name its MCP configuration file: rename the session")

type sessionMCPConfig struct {
	variable string
	path     string
}

func (config sessionMCPConfig) into(env map[string]string) map[string]string {
	if config.path == "" {
		return env
	}
	withPath := make(map[string]string, len(env)+1)
	maps.Copy(withPath, env)
	withPath[config.variable] = config.path
	return withPath
}

func sessionMCPConfigFile(ctx context.Context, store *state.State, keeper *mcpregistry.Keeper, sess state.Session) (sessionMCPConfig, error) {
	variable, declared := declaration.SessionMCPEnv(sess.Vendor)
	if !declared {
		return sessionMCPConfig{}, nil
	}
	if !isSingleSegment(sess.Name) {
		return sessionMCPConfig{}, errMCPSessionName
	}
	dir := filepath.Join(filepath.Dir(DefaultStatePath()), mcpSessionsDir, sess.Name)
	if err := os.RemoveAll(dir); err != nil {
		return sessionMCPConfig{}, err
	}
	servers, err := mcpregistry.Servers(ctx, store, keeper, mcpregistry.Scope{Agent: sess.Agent, Parent: sess.Parent, Session: sess.Name})
	if err != nil {
		return sessionMCPConfig{}, err
	}
	body, err := agent.SessionMCPConfig(servers, agent.SelfBin())
	if err != nil || body == nil {
		return sessionMCPConfig{}, err
	}
	path, err := writeSessionConfig(dir, body)
	if err != nil {
		return sessionMCPConfig{}, err
	}
	context.AfterFunc(ctx, func() { logCleanup(os.RemoveAll(dir)) })
	return sessionMCPConfig{variable: variable, path: path}, nil
}

func isSingleSegment(name string) bool {
	return name != "." && filepath.IsLocal(name) && filepath.Base(name) == name
}

func writeSessionConfig(dir string, body []byte) (string, error) {
	if err := os.MkdirAll(dir, mcpSessionDirOK); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(dir, ".mcp-*")
	if err != nil {
		return "", err
	}
	tmpPath := tmp.Name()
	if err := fillPrivateFile(tmp, body); err != nil {
		return "", errors.Join(err, os.Remove(tmpPath))
	}
	path := filepath.Join(dir, mcpSessionFile)
	if err := os.Rename(tmpPath, path); err != nil {
		return "", errors.Join(err, os.Remove(tmpPath))
	}
	return path, nil
}

func fillPrivateFile(file *os.File, body []byte) error {
	if err := file.Chmod(mcpSessionMode); err != nil {
		return errors.Join(err, file.Close())
	}
	if _, err := file.Write(body); err != nil {
		return errors.Join(err, file.Close())
	}
	return file.Close()
}
