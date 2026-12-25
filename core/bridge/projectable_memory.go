package bridge

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/skills"
)

const (
	maxSearchFetch    = 512
	searchFetchGrowth = 2
	maxLinkLookups    = 256
)

type projectableMemory struct {
	contracts.Memory

	log *slog.Logger
}

// ProjectableMemory hides, whatever its key, every skill skills.IsProjected rejects from recalls, searches, edges and links, and fails a recall of an absent or hidden key with the same error.
func ProjectableMemory(log *slog.Logger, mem contracts.Memory) contracts.Memory {
	if mem == nil {
		return nil
	}
	return projectableMemory{Memory: mem, log: log}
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
	vis := newVisibility(m.log, m.Memory)
	vis.start(append([]contracts.Node{subgraph.Root}, subgraph.Nodes...))
	root, err := vis.node(ctx, subgraph.Root)
	if err != nil {
		return contracts.Subgraph{}, err
	}
	nodes, err := vis.nodes(ctx, subgraph.Nodes)
	if err != nil {
		return contracts.Subgraph{}, err
	}
	edges, err := vis.links(ctx, subgraph.Root.Key, subgraph.Edges)
	if err != nil {
		return contracts.Subgraph{}, err
	}
	vis.report(key)
	return contracts.Subgraph{Root: root, Nodes: nodes, Edges: edges}, nil
}

func absentKey(key string) error {
	return fmt.Errorf("recall %q: %w", key, fs.ErrNotExist)
}

func (m projectableMemory) Search(ctx context.Context, query contracts.Query) ([]contracts.Node, error) {
	fetch := min(query.Limit, maxSearchFetch)
	vis := newVisibility(m.log, m.Memory)
	for {
		probe := query
		probe.Limit = fetch
		raw, err := m.Memory.Search(ctx, probe)
		if err != nil {
			return nil, err
		}
		vis.start(raw)
		visible, err := vis.nodes(ctx, raw)
		if err != nil {
			return nil, err
		}
		if query.Limit <= 0 || len(visible) >= query.Limit || len(raw) < fetch || fetch >= maxSearchFetch {
			vis.report(vis.cutOwner)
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

type droppedLink struct {
	owner, rel, to string
}

type visibility struct {
	mem      contracts.Memory
	log      *slog.Logger
	known    map[string]bool
	lookups  int
	cuts     map[droppedLink]bool
	cutOwner string
}

func newVisibility(log *slog.Logger, mem contracts.Memory) *visibility {
	return &visibility{mem: mem, log: log, known: make(map[string]bool), cuts: make(map[droppedLink]bool)}
}

func (v *visibility) start(nodes []contracts.Node) {
	clear(v.cuts)
	v.cutOwner = ""
	for _, node := range nodes {
		v.known[node.Key] = !unprojectableSkill(node)
	}
}

func (v *visibility) visible(ctx context.Context, key string) (bool, error) {
	if ok, seen := v.known[key]; seen {
		return ok, nil
	}
	if v.lookups >= maxLinkLookups {
		return false, nil
	}
	v.lookups++
	ok, err := v.lookup(ctx, key)
	if err != nil {
		return false, fmt.Errorf("resolve %q: %w", key, err)
	}
	v.known[key] = ok
	return ok, nil
}

func (v *visibility) exhausted(key string) bool {
	_, seen := v.known[key]
	return !seen && v.lookups >= maxLinkLookups
}

func (v *visibility) lookup(ctx context.Context, key string) (bool, error) {
	subgraph, err := v.mem.Recall(ctx, key, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return !unprojectableSkill(subgraph.Root), nil
}

func (v *visibility) nodes(ctx context.Context, nodes []contracts.Node) ([]contracts.Node, error) {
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

func (v *visibility) node(ctx context.Context, node contracts.Node) (contracts.Node, error) {
	links, err := v.links(ctx, node.Key, node.Links)
	if err != nil {
		return contracts.Node{}, err
	}
	node.Links = links
	return node, nil
}

func (v *visibility) links(ctx context.Context, owner string, links []contracts.Link) ([]contracts.Link, error) {
	var out []contracts.Link
	for _, link := range links {
		capped := v.exhausted(link.To)
		ok, err := v.visible(ctx, link.To)
		if err != nil {
			return nil, err
		}
		switch {
		case ok:
			out = append(out, link)
		case capped:
			v.cuts[droppedLink{owner: owner, rel: link.Rel, to: link.To}] = true
			if v.cutOwner == "" {
				v.cutOwner = owner
			}
		}
	}
	return out, nil
}

func (v *visibility) report(root string) {
	if len(v.cuts) == 0 {
		return
	}
	v.log.Warn("link resolution bound reached, links dropped", "root", root, "dropped_links", len(v.cuts), "bound", maxLinkLookups)
}

func unprojectableSkill(node contracts.Node) bool {
	return node.Kind == contracts.KindSkill && !skills.IsProjected(node)
}
