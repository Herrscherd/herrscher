package worktree

import (
	"context"
	"os"
	"path/filepath"
)

// DeleteWorktree removes a listed worktree at path, keeping its branch; a held worktree is refused even with force.
func (i *Inventory) DeleteWorktree(ctx context.Context, path string, force bool) error {
	spot, err := i.deletable(path)
	if err != nil {
		return err
	}
	condition, err := conditionOf(ctx, path)
	if err != nil {
		return err
	}
	switch {
	case condition == Missing:
		return i.checkouts.RemoveMissing(ctx, spot.repository, path)
	case condition == Broken && !force:
		return refuse(RefusedBrokenWorktree, path)
	}
	return i.checkouts.RemoveAt(ctx, spot.repository, path, force)
}

func (i *Inventory) deletable(path string) (place, error) {
	if isSymlink(path) {
		return place{}, refuse(RefusedWorktreePath, path)
	}
	places, err := i.places()
	if err != nil {
		return place{}, err
	}
	spot, listed := placeAt(places, path)
	if !listed {
		return place{}, refuse(RefusedWorktreePath, path)
	}
	if session, held := i.heldBy(path); held {
		return place{}, refuse(RefusedOccupied, session)
	}
	return spot, nil
}

func placeAt(places []place, path string) (place, bool) {
	for _, spot := range places {
		if spot.path == path {
			return spot, true
		}
	}
	return place{}, false
}

func (i *Inventory) heldBy(path string) (string, bool) {
	for _, occupant := range i.workspaces.Occupants() {
		if !occupant.Archived && occupant.Path != "" && filepath.Clean(occupant.Path) == path {
			return occupant.Session, true
		}
	}
	return "", false
}

func conditionOf(ctx context.Context, path string) (Condition, error) {
	if absent(path) {
		return Missing, nil
	}
	own, err := isOwnToplevel(ctx, path)
	if err != nil {
		return Broken, err
	}
	if !own {
		return Broken, nil
	}
	return Readable, nil
}

func isSymlink(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode()&os.ModeSymlink != 0
}
