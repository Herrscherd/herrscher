package host

import (
	"context"
	"os"
	"path/filepath"

	contracts "github.com/Herrscherd/herrscher-contracts"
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

func sessionMCPConfigFile(ctx context.Context, store *state.State, keeper *mcpregistry.Keeper, sess state.Session) (string, error) {
	if sess.Vendor != contracts.VendorClaude || !filepath.IsLocal(sess.Name) {
		return "", nil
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
	if err := os.MkdirAll(dir, mcpSessionDirOK); err != nil {
		return "", err
	}
	path := filepath.Join(dir, mcpSessionFile)
	if err := os.WriteFile(path, body, mcpSessionMode); err != nil {
		return "", err
	}
	context.AfterFunc(ctx, func() { logCleanup(os.RemoveAll(dir)) })
	return path, nil
}
