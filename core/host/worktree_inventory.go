package host

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"slices"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
	"github.com/Herrscherd/herrscher/core/internal/worktree/worktreecmd"
)

func inventoryWorktrees(ctx context.Context, messages *clitext.Messages, instanceID string, src io.Reader, dst io.Writer) error {
	var request worktree.InventoryRequest
	if err := json.NewDecoder(src).Decode(&request); err != nil {
		return err
	}
	worktrees, err := newHostInventory(messages, instanceID, request).Worktrees(ctx)
	if err != nil {
		return err
	}
	encoded, err := worktreecmd.EncodeWorktrees(worktrees)
	if err != nil {
		return err
	}
	return writeLine(dst, encoded)
}

func discardWorktree(ctx context.Context, messages *clitext.Messages, instanceID string, src io.Reader, dst io.Writer) error {
	var request worktree.DiscardRequest
	if err := json.NewDecoder(src).Decode(&request); err != nil {
		return err
	}
	err := newHostInventory(messages, instanceID, request.InventoryRequest).DeleteWorktree(ctx, request.Path, request.Force)
	if refused, ok := errors.AsType[*worktree.RefusedError](err); ok {
		return emitLine(dst, worktree.DiscardReply{Refused: string(refused.Refusal), About: refused.Subject})
	}
	if err != nil {
		return err
	}
	return emitLine(dst, worktree.DiscardReply{Removed: true})
}

func newHostInventory(messages *clitext.Messages, instanceID string, request worktree.InventoryRequest) *worktree.Inventory {
	return worktree.NewInventory(worktree.InventoryNeeds{
		Workspaces: pathWorkspaces{request: request},
		Checkouts:  worktree.NewWorktreer(messages, instanceID),
		Log:        slog.Default(),
	})
}

func emitLine(dst io.Writer, value any) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return writeLine(dst, encoded)
}

func writeLine(dst io.Writer, encoded []byte) error {
	_, err := dst.Write(slices.Concat(encoded, []byte{'\n'}))
	return err
}

type pathWorkspaces struct {
	request worktree.InventoryRequest
}

func (w pathWorkspaces) Root() string { return "" }

func (w pathWorkspaces) Folder(name string) (string, bool) {
	if !filepath.IsAbs(name) {
		return "", false
	}
	return filepath.Clean(name), true
}

func (w pathWorkspaces) CheckRepository(string, string) error { return nil }

func (w pathWorkspaces) Projects() []worktree.Project {
	projects := make([]worktree.Project, 0, len(w.request.Repos))
	for _, repo := range w.request.Repos {
		projects = append(projects, worktree.Project{Name: repo})
	}
	return projects
}

func (w pathWorkspaces) Occupants() []worktree.Occupant {
	occupants := make([]worktree.Occupant, 0, len(w.request.Occupants))
	for _, occupant := range w.request.Occupants {
		occupants = append(occupants, worktree.Occupant{Session: occupant.Session, Path: occupant.Path, Archived: occupant.Archived})
	}
	return occupants
}
