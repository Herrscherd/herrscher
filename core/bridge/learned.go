package bridge

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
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

// ProjectableMemory hides every skill IsProjectedSkill rejects: from recalls, searches, edges and links, and a recall of its key reports fs.ErrNotExist as an absent key does.
func ProjectableMemory(mem contracts.Memory) contracts.Memory {
	if mem == nil {
		return nil
	}
	return projectableMemory{Memory: mem}
}

const maxSearchRounds = 4

func (m projectableMemory) Recall(ctx context.Context, key string, depth int) (contracts.Subgraph, error) {
	subgraph, err := m.Memory.Recall(ctx, key, depth)
	if err != nil {
		return subgraph, err
	}
	if unprojectableSkill(subgraph.Root) {
		return contracts.Subgraph{}, fmt.Errorf("recall %q: %w", key, fs.ErrNotExist)
	}
	vis := newVisibility(m.Memory, append([]contracts.Node{subgraph.Root}, subgraph.Nodes...))
	return contracts.Subgraph{
		Root:  vis.node(ctx, subgraph.Root),
		Nodes: vis.nodes(ctx, subgraph.Nodes),
		Edges: vis.links(ctx, subgraph.Edges),
	}, nil
}

func (m projectableMemory) Search(ctx context.Context, query contracts.Query) ([]contracts.Node, error) {
	fetch := query.Limit
	for round := 1; ; round++ {
		probe := query
		probe.Limit = fetch
		raw, err := m.Memory.Search(ctx, probe)
		if err != nil {
			return nil, err
		}
		visible := newVisibility(m.Memory, raw).nodes(ctx, raw)
		if query.Limit <= 0 || len(visible) >= query.Limit || len(raw) < fetch || round == maxSearchRounds {
			return truncated(visible, query.Limit), nil
		}
		fetch = len(raw) + query.Limit - len(visible)
	}
}

func truncated(nodes []contracts.Node, limit int) []contracts.Node {
	if limit > 0 && len(nodes) > limit {
		return nodes[:limit]
	}
	return nodes
}

type visibility struct {
	mem   contracts.Memory
	known map[string]bool
}

func newVisibility(mem contracts.Memory, nodes []contracts.Node) visibility {
	known := make(map[string]bool, len(nodes))
	for _, node := range nodes {
		known[node.Key] = !unprojectableSkill(node)
	}
	return visibility{mem: mem, known: known}
}

func (v visibility) visible(ctx context.Context, key string) bool {
	if ok, seen := v.known[key]; seen {
		return ok
	}
	ok := v.lookup(ctx, key)
	v.known[key] = ok
	return ok
}

func (v visibility) lookup(ctx context.Context, key string) bool {
	sg, err := v.mem.Recall(ctx, key, 0)
	return err == nil && !unprojectableSkill(sg.Root)
}

func (v visibility) nodes(ctx context.Context, nodes []contracts.Node) []contracts.Node {
	var out []contracts.Node
	for _, node := range nodes {
		if v.visible(ctx, node.Key) {
			out = append(out, v.node(ctx, node))
		}
	}
	return out
}

func (v visibility) node(ctx context.Context, node contracts.Node) contracts.Node {
	node.Links = v.links(ctx, node.Links)
	return node
}

func (v visibility) links(ctx context.Context, links []contracts.Link) []contracts.Link {
	var out []contracts.Link
	for _, link := range links {
		if v.visible(ctx, link.To) {
			out = append(out, link)
		}
	}
	return out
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
