package manager

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/session/workplace"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type placement struct {
	workplace.Placed

	mcp     agent.MCPSelection
	hookErr error
}

func (h *Handler) placeSession(ctx context.Context, input contracts.Input, req *createRequest) (placement, error) {
	placed, err := h.places.Place(ctx, workplace.Wanted{
		Session:    req.name,
		Host:       req.hostName,
		Project:    input.Get(projectParam),
		Repository: req.repo,
		Clone:      input.Get("clone"),
		Branch:     req.branch,
		Base:       req.base,
		Agent:      req.runtime.Agent,
		Shared:     req.shared,
	})
	if err != nil {
		return placement{}, err
	}
	place, err := h.provisionPlace(ctx, req, placed)
	if err != nil {
		placed.Release()
		return placement{}, err
	}
	return place, nil
}

func (h *Handler) provisionPlace(ctx context.Context, req *createRequest, placed workplace.Placed) (placement, error) {
	provisioned, err := h.folders.Provision(ctx, Provisioning{
		Session:       req.name,
		Agent:         req.runtime.Agent,
		Parent:        req.options.parent,
		Host:          req.hostName,
		Folder:        placed.Folder,
		Language:      req.lang,
		AsksApprovals: req.mode != "",
		Launch: func(ctx context.Context, profile agent.Agent) (Launched, error) {
			return h.settleLaunch(ctx, req, profile)
		},
	})
	if err != nil {
		return placement{}, errors.Join(err, h.places.Undo(ctx, placed))
	}
	return placement{Placed: placed, mcp: provisioned.Selection, hookErr: provisioned.HookErr}, nil
}

func (h *Handler) settleLaunch(ctx context.Context, req *createRequest, profile agent.Agent) (Launched, error) {
	if req.runtime.Vendor == "" {
		req.runtime.Vendor = profile.Backend
	}
	if !req.runtime.CmdGiven && profile.Cmd != "" {
		req.runtime.Cmd = profile.Cmd
	}
	kind, err := h.launch.Vendor(ctx, req.runtime)
	if err != nil {
		return Launched{}, err
	}
	if req.mode != "" && req.runtime.Vendor == "" {
		req.runtime.Vendor = kind
	}
	return Launched{Kind: kind, Gated: h.gatesApprovals(req.mode, req.runtime.Vendor)}, nil
}

func heldFolder(sess state.Session) workplace.Held {
	return workplace.Held{Session: sess.Name, Host: sess.Host, Repository: sess.RepoName(), Folder: sess.Worktree, Scratch: sess.Scratch}
}
