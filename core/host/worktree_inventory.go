package host

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
	"github.com/Herrscherd/herrscher/core/internal/worktree/worktreecmd"
)

type inventoryRequest struct {
	Repos []string `json:"repos"`
}

func inventoryWorktrees(ctx context.Context, messages *clitext.Messages, instanceID string, src io.Reader) error {
	var request inventoryRequest
	if err := json.NewDecoder(src).Decode(&request); err != nil {
		return err
	}
	inventory := worktree.NewInventory(worktree.InventoryNeeds{
		Workspaces: pathWorkspaces{repos: request.Repos},
		Checkouts:  worktree.NewWorktreer(messages, instanceID),
		Log:        slog.Default(),
	})
	worktrees, err := inventory.Worktrees(ctx)
	if err != nil {
		return err
	}
	encoded, err := worktreecmd.EncodeWorktrees(worktrees)
	if err != nil {
		return err
	}
	_, err = os.Stdout.Write(slices.Concat(encoded, []byte{'\n'}))
	return err
}

type pathWorkspaces struct {
	repos []string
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
	projects := make([]worktree.Project, 0, len(w.repos))
	for _, repo := range w.repos {
		projects = append(projects, worktree.Project{Name: repo})
	}
	return projects
}

func (w pathWorkspaces) Occupants() []worktree.Occupant { return nil }
