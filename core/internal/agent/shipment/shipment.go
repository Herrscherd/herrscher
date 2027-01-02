// Package shipment carries the files of an agent, or the MCP servers of a session, from the machine of the daemon to a worktree on another machine.
package shipment

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/redact"
)

const (
	privateFileMode = os.FileMode(0o600)
	privateDirMode  = os.FileMode(0o750)
)

// Pack generates the files that assigned needs in remoteWorktree, where herrscher is remoteBin, and returns their archive. It writes nothing on this machine.
func Pack(ctx context.Context, workspaces agent.Workspaces, assigned agent.Agent, remoteWorktree, remoteBin string) (io.Reader, error) {
	files, err := workspaces.Stage(ctx, assigned, remoteWorktree, remoteBin)
	if err != nil {
		return nil, &StageError{Agent: assigned.Name, Cause: err}
	}
	archive, err := archiveOf(files)
	if err != nil {
		return nil, &PackError{Agent: assigned.Name, Cause: err}
	}
	return archive, nil
}

// Unpack puts the files of archive in worktree and records them as Herrscher's own. It refuses before writing anything when a file it would replace is not Herrscher's, or when the settings conflict with those the repository holds.
func Unpack(ctx context.Context, worktree string, archive io.Reader) error {
	return explained(unpack(ctx, worktree, archive))
}

func explained(err error) error {
	if _, unpacking := errors.AsType[*UnpackError](err); unpacking {
		return err
	}
	return agent.Explain(err, "")
}

func unpack(ctx context.Context, worktree string, archive io.Reader) error {
	if err := agent.CheckProviderFiles(ctx, worktree); err != nil {
		return err
	}
	staged, err := readArchive(archive, worktree)
	if err != nil {
		return err
	}
	settings, err := agent.PlanStagedSettings(worktree, staged.settings)
	if err != nil {
		return err
	}
	if err := extract(bytes.NewReader(staged.files), worktree); err != nil {
		return err
	}
	if err := settings.Apply(); err != nil {
		return err
	}
	if err := agent.RecordProviderFiles(worktree); err != nil {
		return err
	}
	return agent.EnsureGitExcludes(ctx, worktree)
}

type serversWire struct {
	Kind         string            `json:"kind"`
	Servers      []agent.MCPServer `json:"servers"`
	SelfToolsOff bool              `json:"selfToolsOff,omitempty"`
}

// PackServers returns the selected MCP servers of a session without an agent, for the backend kind.
func PackServers(kind string, selection agent.MCPSelection, selfToolsOff bool) (io.Reader, error) {
	payload, err := json.Marshal(serversWire{Kind: kind, Servers: selection.Servers, SelfToolsOff: selfToolsOff || selection.SelfToolsOff})
	if err != nil {
		return nil, err
	}
	return bytes.NewReader(payload), nil
}

// UnpackServers provisions worktree with the MCP servers of payload. The sender decides whether the self tools are served: workspacesOf returns the workspaces of this machine for its choice.
func UnpackServers(ctx context.Context, workspacesOf func(selfToolsOff bool) agent.Workspaces, worktree string, payload io.Reader) error {
	var sent serversWire
	if err := json.NewDecoder(payload).Decode(&sent); err != nil {
		return agent.Explain(redact.JSONError(err), "")
	}
	failure := workspacesOf(sent.SelfToolsOff).ProvisionMCP(ctx, agent.SessionWorkspace{
		Worktree:  worktree,
		Kind:      sent.Kind,
		Selection: agent.MCPSelection{Servers: sent.Servers},
	})
	return agent.Explain(failure, "")
}
