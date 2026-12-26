package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/declaration"
)

const (
	permissionsPrefix = "permissions."
	markdownExtension = ".md"
	userInclude       = "@" + userFile
	minimumReaders    = 2
)

// Delivery is one file the declared backend of an agent writes into a worktree, with what the file carries that the host can tell.
type Delivery struct {
	Path       string   `json:"path"`
	Source     string   `json:"source,omitempty"`
	Includes   []string `json:"includes,omitempty"`
	Readers    []string `json:"readers,omitempty"`
	Servers    *int     `json:"servers,omitempty"`
	Permission string   `json:"permission,omitempty"`
}

type deliveryPlan struct {
	owned       contracts.OwnedPaths
	soulPath    string
	userSent    bool
	sharedFound bool
	mcpPath     string
	servers     int
	permPath    string
	permission  string
}

// Delivered returns the files the declared backend of the agent writes into a worktree, sorted by path. It is computed from the declarations and the agent's own files: nothing is written, no process is started and no secret is read.
func (r *Roster) Delivered(ctx context.Context, name string) ([]Delivery, error) {
	current, found := r.needs.Store.Get(name)
	if !found {
		return nil, &NotFoundError{Name: name}
	}
	if r.needs.MCPServers != nil {
		current.MCPSource = r.needs.MCPServers(ctx, name)
	}
	decl, ok := declaration.Of(current.Backend)
	if !ok {
		return []Delivery{}, nil
	}
	_, sharedFound, err := r.needs.Store.SharedSoul()
	if err != nil {
		return nil, err
	}
	plan, err := planOf(current, decl, sharedFound)
	if err != nil {
		return nil, err
	}
	rows := make([]Delivery, 0, len(decl.Owned.Worktree))
	for _, rel := range slices.Sorted(slices.Values(decl.Owned.Worktree)) {
		rows = append(rows, plan.rowOf(rel))
	}
	return rows, nil
}

func planOf(current Agent, decl *contracts.BackendDeclaration, sharedFound bool) (deliveryPlan, error) {
	plan := deliveryPlan{
		owned:       decl.Owned,
		soulPath:    soulPathOf(decl.Owned),
		userSent:    slices.ContainsFunc(decl.Owned.Worktree, isUserFile),
		sharedFound: sharedFound,
	}
	if decl.MCPConfig != nil {
		plan.mcpPath = pathWithExtension(decl.Owned.Worktree, decl.MCPConfig.Extension())
	}
	if plan.mcpPath != "" {
		selection, err := current.SelectMCP("")
		if err != nil {
			return deliveryPlan{}, err
		}
		plan.servers = len(selection.Servers)
	}
	plan.permPath = permissionFileOf(decl.Owned)
	if plan.permPath != "" {
		mode, err := permissionModeOf(current.Home)
		if err != nil {
			return deliveryPlan{}, err
		}
		plan.permission = mode
	}
	return plan, nil
}

func (p deliveryPlan) rowOf(rel string) Delivery {
	row := Delivery{Path: rel}
	if rel == p.soulPath {
		row.Source = soulFile
		if p.sharedFound && p.userSent {
			row.Includes = []string{userInclude}
		}
	}
	if readers := readersOf(rel); len(readers) >= minimumReaders {
		row.Readers = readers
	}
	if rel == p.mcpPath {
		servers := p.servers
		row.Servers = &servers
	}
	if rel == p.permPath && p.permission != "" {
		row.Permission = p.permission
	}
	return row
}

func soulPathOf(owned contracts.OwnedPaths) string {
	for _, rel := range owned.Worktree {
		if slices.Contains(owned.Overwritten, rel) && filepath.Ext(rel) == markdownExtension && !isUserFile(rel) {
			return rel
		}
	}
	return ""
}

func pathWithExtension(paths []string, extension string) string {
	for _, rel := range paths {
		if extension != "" && filepath.Ext(rel) == extension {
			return rel
		}
	}
	return ""
}

func permissionFileOf(owned contracts.OwnedPaths) string {
	for _, file := range owned.Merged {
		if filepath.Base(file.Path) == settingsFile && slices.ContainsFunc(file.Lists, isPermissionList) {
			return file.Path
		}
	}
	return ""
}

func isPermissionList(list string) bool {
	return strings.HasPrefix(list, permissionsPrefix)
}

func isUserFile(rel string) bool {
	return filepath.Base(rel) == userFile
}

func readersOf(rel string) []string {
	readers := declaration.Kinds(func(decl *contracts.BackendDeclaration) bool {
		return slices.Contains(decl.Owned.Worktree, rel)
	})
	slices.Sort(readers)
	return readers
}

func permissionModeOf(home string) (string, error) {
	raw, err := os.ReadFile(filepath.Clean(filepath.Join(home, settingsFile)))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read %s: %w", settingsFile, err)
	}
	var settings struct {
		Permissions struct {
			DefaultMode string `json:"defaultMode"`
		} `json:"permissions"`
	}
	if err := json.Unmarshal(raw, &settings); err != nil {
		return "", fmt.Errorf("read %s: %w", settingsFile, err)
	}
	return settings.Permissions.DefaultMode, nil
}
