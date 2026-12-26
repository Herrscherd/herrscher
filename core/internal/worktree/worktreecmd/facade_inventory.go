package worktreecmd

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"path/filepath"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

func (f Facade) inventory(ctx context.Context, input contracts.Input) error {
	var request worktree.InventoryRequest
	inventory, err := f.requested(input, &request, &request)
	if err != nil {
		return err
	}
	worktrees, err := inventory.Worktrees(ctx)
	if err != nil {
		return err
	}
	return f.answer(viewOfWorktrees(worktrees))
}

func (f Facade) discard(ctx context.Context, input contracts.Input) error {
	var request worktree.DiscardRequest
	inventory, err := f.requested(input, &request, &request.InventoryRequest)
	if err != nil {
		return err
	}
	err = inventory.DeleteWorktree(ctx, request.Path, request.Force)
	if refused, ok := errors.AsType[*worktree.RefusedError](err); ok {
		return f.answer(worktree.DiscardReply{Refused: string(refused.Refusal), About: refused.Subject})
	}
	if err != nil {
		return err
	}
	return f.answer(worktree.DiscardReply{Removed: true})
}

func (f Facade) requested(input contracts.Input, request any, facts *worktree.InventoryRequest) (*worktree.Inventory, error) {
	owner := input.Get(paramInstance)
	if !f.ValidInstance(owner) {
		return nil, &InvalidInstanceError{Instance: owner}
	}
	if err := json.NewDecoder(f.In).Decode(request); err != nil {
		return nil, err
	}
	return worktree.NewInventory(worktree.InventoryNeeds{
		Workspaces: requestedWorkspaces{request: facts},
		Checkouts:  worktree.NewWorktreer(f.Messages, owner),
		Log:        slog.Default(),
	}), nil
}

type requestedWorkspaces struct {
	request *worktree.InventoryRequest
}

func (w requestedWorkspaces) Root() string { return "" }

func (w requestedWorkspaces) Folder(name string) (string, bool) {
	if !filepath.IsAbs(name) {
		return "", false
	}
	return filepath.Clean(name), true
}

func (w requestedWorkspaces) CheckRepository(string, string) error { return nil }

func (w requestedWorkspaces) Projects() []worktree.Project {
	projects := make([]worktree.Project, 0, len(w.request.Repos))
	for _, repo := range w.request.Repos {
		projects = append(projects, worktree.Project{Name: repo})
	}
	return projects
}

func (w requestedWorkspaces) Occupants() []worktree.Occupant {
	occupants := make([]worktree.Occupant, 0, len(w.request.Occupants))
	for _, occupant := range w.request.Occupants {
		occupants = append(occupants, worktree.Occupant{Session: occupant.Session, Path: occupant.Path, Archived: occupant.Archived})
	}
	return occupants
}
