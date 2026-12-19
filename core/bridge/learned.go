package bridge

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/skills"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

type skillSource interface {
	LearnedSkills(ctx context.Context) ([]contracts.Node, error)
}

type skillUser interface {
	SkillUsed(ctx context.Context, names []string)
}

// ProjectLearnedSkills writes the active learned skills under the learned roots of cwd.
func ProjectLearnedSkills(ctx context.Context, log *slog.Logger, orch contracts.Orchestrator, cwd string) {
	src, ok := orch.(skillSource)
	if !ok {
		return
	}
	if linked := skills.LinkedLearnedDir(cwd); linked != "" {
		log.Warn("learned skills not projected: a directory of the projection is a symbolic link", "path", linked)
		return
	}
	nodes, err := src.LearnedSkills(ctx)
	if err != nil {
		log.Warn("learned skills unavailable; this session runs on the skills already on disk", "err", err)
		for _, root := range skills.LearnedRoots(cwd) {
			pruneProjection(log, root, keepCurrent)
		}
		return
	}
	for _, root := range skills.LearnedRoots(cwd) {
		projectSkills(log, root, nodes)
	}
}

type projectableMemory struct {
	contracts.Memory
}

// ProjectableMemory is the memory an orchestrator recalls from and searches: the skills IsProjectedSkill rejects are left out of every recall and search, so the orchestrator's de-duplication never keeps one of them over a projectable skill of the same name.
func ProjectableMemory(mem contracts.Memory) contracts.Memory {
	if mem == nil {
		return nil
	}
	return projectableMemory{Memory: mem}
}

func (m projectableMemory) Recall(ctx context.Context, key string, depth int) (contracts.Subgraph, error) {
	subgraph, err := m.Memory.Recall(ctx, key, depth)
	if err != nil {
		return subgraph, err
	}
	subgraph.Nodes = projectableNodes(subgraph.Nodes)
	return subgraph, nil
}

func (m projectableMemory) Search(ctx context.Context, q contracts.Query) ([]contracts.Node, error) {
	nodes, err := m.Memory.Search(ctx, q)
	if err != nil {
		return nodes, err
	}
	return projectableNodes(nodes), nil
}

func projectableNodes(nodes []contracts.Node) []contracts.Node {
	return slices.DeleteFunc(slices.Clone(nodes), unprojectableSkill)
}

func unprojectableSkill(node contracts.Node) bool {
	return node.Kind == contracts.KindSkill && !IsProjectedSkill(node)
}

func projectSkills(log *slog.Logger, root string, nodes []contracts.Node) {
	if len(nodes) == 0 {
		pruneProjection(log, root, keepNothing)
		return
	}
	if err := os.MkdirAll(root, dirShared); err != nil {
		log.Warn("cannot create the learned-skill root", "root", root, "err", err)
		return
	}
	kept := make(map[string]bool, len(nodes))
	for _, node := range nodes {
		body, ok := renderSkill(node)
		if !ok {
			continue
		}
		folder := skills.LearnedDirName(node.Key)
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
	if err := os.MkdirAll(dir, dirShared); err != nil {
		return err
	}
	skillPath := filepath.Join(dir, "SKILL.md")
	return atomicfile.Write(skillPath, []byte(body), fileSecret)
}

func keepNothing(string) bool { return false }

func keepCurrent(name string) bool { return !skills.IsLegacyLearnedDir(name) }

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

// IsProjectedSkill reports whether a learned skill is written to a session's projection: an active skill with a body and a name a folder can carry.
func IsProjectedSkill(node contracts.Node) bool {
	if node.Kind != contracts.KindSkill || !isLiveSkillState(node.Meta[contracts.MetaState]) {
		return false
	}
	name := skillName(node)
	return strings.TrimSpace(node.Body) != "" && name != "" && name != "." && name != ".." &&
		!strings.ContainsRune(name, '\\') && !strings.ContainsFunc(name, unsafeInName)
}

func isLiveSkillState(state string) bool {
	return state == "" || state == contracts.StateActive
}

func skillName(node contracts.Node) string {
	return node.Key[strings.LastIndex(node.Key, "/")+1:]
}

func renderSkill(node contracts.Node) (string, bool) {
	if !IsProjectedSkill(node) {
		return "", false
	}
	var out strings.Builder
	out.WriteString("---\nname: ")
	out.WriteString(skillName(node))
	out.WriteString("\ndescription: ")
	out.WriteString(skills.NormalizeDescription(node.Title))
	out.WriteString("\n---\n")
	out.WriteString(strings.TrimSpace(node.Body))
	_ = out.WriteByte('\n')
	return out.String(), true
}

func unsafeInName(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }

func reportSkillUse(ctx context.Context, orch contracts.Orchestrator, names []string) {
	if len(names) == 0 {
		return
	}
	if u, ok := orch.(skillUser); ok {
		u.SkillUsed(ctx, names)
	}
}
