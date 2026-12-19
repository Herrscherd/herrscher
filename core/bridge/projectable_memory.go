package bridge

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	maxSearchFetch    = 512
	searchFetchGrowth = 2
)

type projectableMemory struct {
	contracts.Memory
}

// ProjectableMemory hides every skill IsProjectedSkill rejects from recalls, searches, edges and links, and fails a recall of an absent or hidden key with the same error.
func ProjectableMemory(mem contracts.Memory) contracts.Memory {
	if mem == nil {
		return nil
	}
	return projectableMemory{Memory: mem}
}

func (m projectableMemory) Recall(ctx context.Context, key string, depth int) (contracts.Subgraph, error) {
	subgraph, err := m.Memory.Recall(ctx, key, depth)
	if errors.Is(err, fs.ErrNotExist) {
		return contracts.Subgraph{}, absentKey(key)
	}
	if err != nil {
		return contracts.Subgraph{}, err
	}
	if unprojectableSkill(subgraph.Root) {
		return contracts.Subgraph{}, absentKey(key)
	}
	vis := newVisibility(m.Memory, append([]contracts.Node{subgraph.Root}, subgraph.Nodes...))
	root, err := vis.node(ctx, subgraph.Root)
	if err != nil {
		return contracts.Subgraph{}, err
	}
	nodes, err := vis.nodes(ctx, subgraph.Nodes)
	if err != nil {
		return contracts.Subgraph{}, err
	}
	edges, err := vis.links(ctx, subgraph.Edges)
	if err != nil {
		return contracts.Subgraph{}, err
	}
	return contracts.Subgraph{Root: root, Nodes: nodes, Edges: edges}, nil
}

func absentKey(key string) error {
	return fmt.Errorf("recall %q: %w", key, fs.ErrNotExist)
}

func (m projectableMemory) Search(ctx context.Context, query contracts.Query) ([]contracts.Node, error) {
	fetch := min(query.Limit, maxSearchFetch)
	for {
		probe := query
		probe.Limit = fetch
		raw, err := m.Memory.Search(ctx, probe)
		if err != nil {
			return nil, err
		}
		visible, err := newVisibility(m.Memory, raw).nodes(ctx, raw)
		if err != nil {
			return nil, err
		}
		if query.Limit <= 0 || len(visible) >= query.Limit || len(raw) < fetch || fetch >= maxSearchFetch {
			return truncated(visible, query.Limit), nil
		}
		fetch = min(searchFetchGrowth*fetch, maxSearchFetch)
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

func (v visibility) visible(ctx context.Context, key string) (bool, error) {
	if ok, seen := v.known[key]; seen {
		return ok, nil
	}
	if !hasSkillKeyShape(key) {
		return true, nil
	}
	ok, err := v.lookup(ctx, key)
	if err != nil {
		return false, err
	}
	v.known[key] = ok
	return ok, nil
}

func (v visibility) lookup(ctx context.Context, key string) (bool, error) {
	subgraph, err := v.mem.Recall(ctx, key, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return !unprojectableSkill(subgraph.Root), nil
}

func (v visibility) nodes(ctx context.Context, nodes []contracts.Node) ([]contracts.Node, error) {
	var out []contracts.Node
	for _, node := range nodes {
		ok, err := v.visible(ctx, node.Key)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		linked, err := v.node(ctx, node)
		if err != nil {
			return nil, err
		}
		out = append(out, linked)
	}
	return out, nil
}

func (v visibility) node(ctx context.Context, node contracts.Node) (contracts.Node, error) {
	links, err := v.links(ctx, node.Links)
	if err != nil {
		return contracts.Node{}, err
	}
	node.Links = links
	return node, nil
}

func (v visibility) links(ctx context.Context, links []contracts.Link) ([]contracts.Link, error) {
	var out []contracts.Link
	for _, link := range links {
		ok, err := v.visible(ctx, link.To)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, link)
		}
	}
	return out, nil
}

func unprojectableSkill(node contracts.Node) bool {
	return node.Kind == contracts.KindSkill && !IsProjectedSkill(node)
}

func hasSkillKeyShape(key string) bool {
	return path.Base(path.Dir(key)) == "skills"
}
