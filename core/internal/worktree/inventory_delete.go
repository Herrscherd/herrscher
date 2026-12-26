package worktree

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"

	"github.com/Herrscherd/herrscher/core/gitenv"
)

// DeleteWorktree removes a listed worktree at path, keeping its branch; a held worktree is refused even with force.
func (i *Inventory) DeleteWorktree(ctx context.Context, path string, force bool) error {
	spot, err := i.deletable(path)
	if err != nil {
		return err
	}
	claim, err := claimPath(path)
	if errors.Is(err, ErrClaimed) {
		return refuse(RefusedReserved, path)
	}
	if err != nil {
		return err
	}
	defer claim.Release()
	if session, held := i.heldBy(path); held {
		return refuse(RefusedOccupied, session)
	}
	condition, err := conditionOf(ctx, path)
	if err != nil {
		return err
	}
	switch {
	case condition == Missing:
		return i.deleteMissing(ctx, spot.repository, path)
	case condition == Broken && !force:
		return refuse(RefusedBrokenWorktree, path)
	case !force:
		if err := i.requireReachableHead(ctx, path); err != nil {
			return err
		}
		if err := i.requireClean(ctx, path); err != nil {
			return err
		}
	}
	return i.checkouts.RemoveAt(ctx, spot.repository, path, force)
}

func (i *Inventory) deleteMissing(ctx context.Context, repository, path string) error {
	registered, err := i.checkouts.registeredWorktree(ctx, repository, path)
	if err != nil {
		return err
	}
	if !registered {
		return refuse(RefusedWorktreePath, path)
	}
	return i.checkouts.RemoveMissing(ctx, repository, path)
}

func (i *Inventory) requireReachableHead(ctx context.Context, path string) error {
	reached, err := gitenv.Command(ctx, "-C", path, "for-each-ref", "--count=1", "--contains", "HEAD", "refs/").Output()
	if err != nil {
		return err
	}
	if len(bytes.TrimSpace(reached)) > 0 {
		return nil
	}
	short, err := gitenv.Command(ctx, "-C", path, "rev-parse", "--short", "HEAD").Output()
	if err != nil {
		return err
	}
	return refuse(RefusedOrphanCommit, strings.TrimSpace(string(short)))
}

func (i *Inventory) requireClean(ctx context.Context, path string) error {
	clean, err := i.checkouts.IsCleanAt(ctx, path)
	if err != nil {
		return err
	}
	if !clean {
		return refuse(RefusedUncommitted, path)
	}
	return nil
}

func (i *Inventory) deletable(path string) (place, error) {
	if isSymlink(path) {
		return place{}, refuse(RefusedWorktreePath, path)
	}
	if session, held := i.heldBy(path); held {
		return place{}, refuse(RefusedOccupied, session)
	}
	places, err := i.places()
	if err != nil {
		return place{}, err
	}
	spot, listed := placeAt(places, path)
	if !listed {
		return place{}, refuse(RefusedWorktreePath, path)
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
	resolved := resolvedPath(path)
	for _, occupant := range i.workspaces.Occupants() {
		if occupant.holds() && resolvedPath(occupant.Path) == resolved {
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
