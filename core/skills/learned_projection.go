package skills

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/Herrscherd/herrscher-contracts/memory"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

type skillSource interface {
	LearnedSkills(ctx context.Context) ([]memory.Node, error)
}

// ProjectLearned writes the active learned skills under the learned roots of cwd. It returns the name of each one the session is offered, mapped to its key, leaving out a name a skill of the repository already holds, which the session loads first.
func ProjectLearned(ctx context.Context, log *slog.Logger, orch memory.Orchestrator, cwd string) map[string]string {
	src, ok := orch.(skillSource)
	if !ok {
		return nil
	}
	if linked := LinkedLearnedDir(cwd); linked != "" {
		log.Warn("learned skills not projected: a directory of the projection is a symbolic link", "path", linked)
		return nil
	}
	nodes, err := src.LearnedSkills(ctx)
	if err != nil {
		log.Warn("learned skills unavailable; this session runs on the skills already on disk", "err", err)
		for _, root := range LearnedRoots(cwd) {
			pruneProjection(log, root, keepCurrent)
		}
		return nil
	}
	for _, root := range LearnedRoots(cwd) {
		projectSkills(log, root, nodes)
	}
	return offeredLearned(cwd, nodes)
}

func offeredLearned(cwd string, nodes []memory.Node) map[string]string {
	repo := make(map[string]bool)
	for _, found := range Discover(under(cwd, declaration.SkillsDirs())) {
		repo[found.Name] = true
	}
	offered := make(map[string]string, len(nodes))
	for _, node := range nodes {
		name := LearnedName(node.Key)
		if IsProjected(node) && !repo[name] {
			offered[name] = node.Key
		}
	}
	return offered
}

func projectSkills(log *slog.Logger, root string, nodes []memory.Node) {
	if len(nodes) == 0 {
		pruneProjection(log, root, keepNothing)
		return
	}
	if err := os.MkdirAll(root, privateDirMode); err != nil {
		log.Warn("cannot create the learned-skill root", "root", root, "err", err)
		return
	}
	kept := make(map[string]bool, len(nodes))
	for _, node := range nodes {
		body, ok := RenderLearned(LearnedName(node.Key), node)
		if !ok {
			continue
		}
		folder := LearnedDirName(node.Key)
		dir := filepath.Join(root, folder)
		if err := writeSkillFile(dir, body); err != nil {
			log.Warn("cannot write a learned skill", "dir", dir, "err", err)
			continue
		}
		kept[folder] = true
	}
	pruneProjection(log, root, func(name string) bool { return kept[name] })
}

var errLinkedSkillDir = errors.New("the skill directory is a symbolic link")

func writeSkillFile(dir, body string) error {
	if info, err := os.Lstat(dir); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return errLinkedSkillDir
	}
	if err := os.MkdirAll(dir, privateDirMode); err != nil {
		return err
	}
	skillPath := filepath.Join(dir, "SKILL.md")
	return atomicfile.Write(skillPath, []byte(body), privateFileMode)
}

func keepNothing(string) bool { return false }

func keepCurrent(name string) bool { return !IsLegacyLearnedDir(name) }

func pruneProjection(log *slog.Logger, root string, keep func(name string) bool) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if keep(entry.Name()) {
			continue
		}
		if err := os.RemoveAll(filepath.Join(root, entry.Name())); err != nil {
			log.Warn("cannot remove a learned skill that is no longer active", "name", entry.Name(), "err", err)
		}
	}
}
