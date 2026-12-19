package bridge

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

type keyedMemory struct {
	contracts.Memory

	nodes map[string]contracts.Node
	order []string
}

func (m keyedMemory) Recall(_ context.Context, key string, depth int) (contracts.Subgraph, error) {
	root, ok := m.nodes[key]
	if !ok {
		return contracts.Subgraph{}, fmt.Errorf("load %q: %w", key, fs.ErrNotExist)
	}
	sg := contracts.Subgraph{Root: root, Edges: root.Links}
	if depth > 0 {
		for _, link := range root.Links {
			if child, ok := m.nodes[link.To]; ok {
				sg.Nodes = append(sg.Nodes, child)
			}
		}
	}
	return sg, nil
}

func (m keyedMemory) Search(_ context.Context, q contracts.Query) ([]contracts.Node, error) {
	var out []contracts.Node
	for _, key := range m.order {
		if q.Limit > 0 && len(out) == q.Limit {
			break
		}
		out = append(out, m.nodes[key])
	}
	return out, nil
}

func archivedSkill(key string) contracts.Node {
	node := learnedNode(key, "Old", "Body.")
	node.Meta = map[string]string{contracts.MetaState: contracts.StateArchived}
	return node
}

func keysOf(nodes []contracts.Node) []string {
	keys := make([]string, 0, len(nodes))
	for _, node := range nodes {
		keys = append(keys, node.Key)
	}
	return keys
}

func linksTo(links []contracts.Link) []string {
	targets := make([]string, 0, len(links))
	for _, link := range links {
		targets = append(targets, link.To)
	}
	return targets
}

const (
	projectKey    = "projects/p"
	sharedDeploy  = "projects/p/skills/deploy"
	privateDeploy = "agents/alpha/skills/deploy"
	archivedOld   = "agents/alpha/skills/old"
	archivedLate  = "agents/beta/skills/late"
)

func hiddenWorldMemory() keyedMemory {
	project := contracts.Node{Key: projectKey, Kind: contracts.KindProject, Title: "p", Links: []contracts.Link{
		{To: sharedDeploy, Rel: "has"},
		{To: archivedOld, Rel: "has"},
		{To: privateDeploy, Rel: "has"},
	}}
	shared := learnedNode(sharedDeploy, "Shared", "Run make ship.")
	shared.Links = []contracts.Link{{To: archivedOld, Rel: "supersedes"}}
	private := learnedNode(privateDeploy, "Private", " ")
	return keyedMemory{
		nodes: map[string]contracts.Node{
			projectKey:    project,
			sharedDeploy:  shared,
			privateDeploy: private,
			archivedOld:   archivedSkill(archivedOld),
		},
	}
}

func TestProjectableMemoryRecallOfAHiddenSkillReportsAnAbsentKey(t *testing.T) {
	mem := ProjectableMemory(hiddenWorldMemory())
	for _, key := range []string{archivedOld, privateDeploy} {
		sg, err := mem.Recall(context.Background(), key, 0)
		if !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("Recall(%q) error = %v, want an absent key (fs.ErrNotExist)", key, err)
		}
		if sg.Root.Key != "" || sg.Root.Body != "" {
			t.Fatalf("Recall(%q) returned root %+v, want none", key, sg.Root)
		}
	}
}

func TestProjectableMemoryRecallLeavesOutEdgesAndLinksToHiddenSkills(t *testing.T) {
	mem := ProjectableMemory(hiddenWorldMemory())

	sg, err := mem.Recall(context.Background(), projectKey, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := linksTo(sg.Edges), []string{sharedDeploy}; !slices.Equal(got, want) {
		t.Fatalf("edges to %v, want %v", got, want)
	}
	if got, want := linksTo(sg.Root.Links), []string{sharedDeploy}; !slices.Equal(got, want) {
		t.Fatalf("root links to %v, want %v", got, want)
	}
	if got, want := keysOf(sg.Nodes), []string{sharedDeploy}; !slices.Equal(got, want) {
		t.Fatalf("recalled %v, want %v", got, want)
	}
	if links := sg.Nodes[0].Links; len(links) != 0 {
		t.Fatalf("shared skill links to %v, want none: the link to an archived skill reveals its key", linksTo(links))
	}
}

func TestProjectableMemoryRecallDropsAnEdgeToAHiddenSkillOutsideTheWalk(t *testing.T) {
	mem := ProjectableMemory(hiddenWorldMemory())

	sg, err := mem.Recall(context.Background(), sharedDeploy, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := linksTo(sg.Edges); len(got) != 0 {
		t.Fatalf("edges to %v, want none: the target is an archived skill the walk did not reach", got)
	}
}

func TestProjectableMemorySearchAsksAgainUntilItHasLimitVisibleNodes(t *testing.T) {
	world := keyedMemory{
		nodes: map[string]contracts.Node{
			privateDeploy:                learnedNode(privateDeploy, "Private", " "),
			archivedOld:                  archivedSkill(archivedOld),
			"agents/beta/skills/private": learnedNode("agents/beta/skills/private", "Private", " "),
			sharedDeploy:                 linkedShared(),
			"projects/q/skills/deploy":   learnedNode("projects/q/skills/deploy", "Shared", "Run make ship."),
			"projects/r/skills/deploy":   learnedNode("projects/r/skills/deploy", "Shared", "Run make ship."),
			archivedLate:                 archivedSkill(archivedLate),
		},
		order: []string{
			privateDeploy, archivedOld, "agents/beta/skills/private", sharedDeploy,
			"projects/q/skills/deploy", "projects/r/skills/deploy", archivedLate,
		},
	}
	mem := ProjectableMemory(world)

	hits, err := mem.Search(context.Background(), contracts.Query{Text: "deploy", Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := keysOf(hits), []string{sharedDeploy, "projects/q/skills/deploy"}; !slices.Equal(got, want) {
		t.Fatalf("searched %v, want %v", got, want)
	}
	if got := linksTo(hits[0].Links); len(got) != 0 {
		t.Fatalf("searched node links to %v, want none: the target is an archived skill", got)
	}

	all, err := mem.Search(context.Background(), contracts.Query{Text: "deploy", Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := keysOf(all), []string{sharedDeploy, "projects/q/skills/deploy", "projects/r/skills/deploy"}; !slices.Equal(got, want) {
		t.Fatalf("unbounded search %v, want %v", got, want)
	}
}

func linkedShared() contracts.Node {
	shared := learnedNode(sharedDeploy, "Shared", "Run make ship.")
	shared.Links = []contracts.Link{{To: archivedLate, Rel: "supersedes"}}
	return shared
}
