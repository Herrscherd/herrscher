package host

import (
	"context"
	"errors"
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

func sessionMCPConfigFile(ctx context.Context, store *state.State, keeper *mcpregistry.Keeper, sess state.Session) (string, error) {
	if _, declared := declaration.Workspace(sess.Vendor); !declared {
		return "", nil
	}
	if !isSingleSegment(sess.Name) {
		return "", errMCPSessionName
	}
	dir := filepath.Join(filepath.Dir(DefaultStatePath()), mcpSessionsDir, sess.Name)
	if err := os.RemoveAll(dir); err != nil {
		return "", err
	}
	servers, err := mcpregistry.Servers(ctx, store, keeper, mcpregistry.Scope{Agent: sess.Agent, Parent: sess.Parent, Session: sess.Name})
	if err != nil {
		return "", err
	}
	body, err := agent.SessionMCPConfig(servers, agent.SelfBin())
	if err != nil || body == nil {
		return "", err
	}
	path, err := writeSessionConfig(dir, body)
	if err != nil {
		return "", err
	}
	context.AfterFunc(ctx, func() { logCleanup(os.RemoveAll(dir)) })
	return path, nil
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
