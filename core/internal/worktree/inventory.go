package worktree

import (
	"context"
	"errors"
	"log/slog"

	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
)

// InventoryNeeds is what an [Inventory] works with.
type InventoryNeeds struct {
	Workspaces Workspaces
	Checkouts  *Worktreer
	Log        *slog.Logger
}

// Inventory answers which worktrees and branches the repositories of the workspace hold, and tidies them.
type Inventory struct {
	workspaces Workspaces
	checkouts  *Worktreer
	log        *slog.Logger
}

// NewInventory returns an [Inventory] over needs.
func NewInventory(needs InventoryNeeds) *Inventory {
	return &Inventory{workspaces: needs.Workspaces, checkouts: needs.Checkouts, log: needs.Log}
}

func (i *Inventory) locate(ctx context.Context, target Target) (string, error) {
	return LocateRepository(ctx, i.workspaces, target)
}

func resolveBase(ctx context.Context, dir, subject string) (string, error) {
	base, err := sessiondiff.ResolveBase(ctx, dir)
	if errors.Is(err, sessiondiff.ErrNoBase) {
		return "", refuse(RefusedNoBase, subject)
	}
	if errors.Is(err, sessiondiff.ErrStaleBase) {
		return "", refuse(RefusedStaleBase, subject)
	}
	return base, err
}
