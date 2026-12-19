package bridge

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/obs"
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
	mem := ProjectableMemory(testLogger(), hiddenWorldMemory())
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
	mem := ProjectableMemory(testLogger(), hiddenWorldMemory())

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
	mem := ProjectableMemory(testLogger(), hiddenWorldMemory())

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
	mem := ProjectableMemory(testLogger(), world)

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

type tallyMemory struct {
	keyedMemory

	recalls  []string
	searches int
}

func (m *tallyMemory) Recall(ctx context.Context, key string, depth int) (contracts.Subgraph, error) {
	m.recalls = append(m.recalls, key)
	return m.keyedMemory.Recall(ctx, key, depth)
}

func (m *tallyMemory) Search(ctx context.Context, q contracts.Query) ([]contracts.Node, error) {
	m.searches++
	return m.keyedMemory.Search(ctx, q)
}

type storeMemory struct {
	keyedMemory
}

func (m storeMemory) Recall(ctx context.Context, key string, depth int) (contracts.Subgraph, error) {
	if _, ok := m.nodes[key]; !ok {
		return contracts.Subgraph{}, fmt.Errorf("store: load %q: openat /notes/%s.md: %w", key, key, fs.ErrNotExist)
	}
	return m.keyedMemory.Recall(ctx, key, depth)
}

type failingMemory struct {
	keyedMemory

	failing string
}

var errStoreUnreadable = errors.New("store unreadable")

const brokenSkill = "projects/p/skills/broken"

func (m failingMemory) Recall(ctx context.Context, key string, depth int) (contracts.Subgraph, error) {
	if key == m.failing {
		return contracts.Subgraph{}, errStoreUnreadable
	}
	return m.keyedMemory.Recall(ctx, key, depth)
}

type unlimitedMemory struct {
	keyedMemory
}

func (m unlimitedMemory) Search(ctx context.Context, q contracts.Query) ([]contracts.Node, error) {
	q.Limit = 0
	return m.keyedMemory.Search(ctx, q)
}

type endlessMemory struct {
	contracts.Memory

	searches int
}

func (m *endlessMemory) Recall(context.Context, string, int) (contracts.Subgraph, error) {
	return contracts.Subgraph{}, fs.ErrNotExist
}

func (m *endlessMemory) Search(_ context.Context, q contracts.Query) ([]contracts.Node, error) {
	m.searches++
	if m.searches > 12 {
		return nil, nil
	}
	out := make([]contracts.Node, 0, q.Limit)
	for i := range q.Limit {
		out = append(out, archivedSkill(fmt.Sprintf("agents/x%d/skills/old", i)))
	}
	return out, nil
}

func hiddenThenVisibleWorld(hidden, visible int) keyedMemory {
	world := keyedMemory{nodes: make(map[string]contracts.Node)}
	for i := range hidden {
		key := fmt.Sprintf("agents/a/skills/old%02d", i)
		world.nodes[key] = archivedSkill(key)
		world.order = append(world.order, key)
	}
	for i := range visible {
		key := fmt.Sprintf("projects/p/skills/live%d", i)
		world.nodes[key] = learnedNode(key, "Live", "Run make ship.")
		world.order = append(world.order, key)
	}
	return world
}

func TestProjectableMemoryRecallRendersAHiddenKeyLikeAnAbsentOne(t *testing.T) {
	mem := ProjectableMemory(testLogger(), storeMemory{keyedMemory: hiddenWorldMemory()})

	for _, key := range []string{"agents/nobody/skills/missing", archivedOld, privateDeploy} {
		_, err := mem.Recall(context.Background(), key, 0)
		if want := fmt.Sprintf("recall %q: %v", key, fs.ErrNotExist); err == nil || err.Error() != want {
			t.Fatalf("Recall(%q) error = %v, want %q: a hidden skill and an absent key must read the same", key, err, want)
		}
		if !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("Recall(%q) error = %v, want fs.ErrNotExist", key, err)
		}
	}
}

func TestProjectableMemoryRecallResolvesEachLinkTargetOnce(t *testing.T) {
	var links []contracts.Link
	nodes := make(map[string]contracts.Node)
	for i := range 5 {
		key := fmt.Sprintf("projects/p/notes/%d", i)
		nodes[key] = contracts.Node{Key: key, Kind: contracts.KindProject, Title: "note"}
		links = append(links, contracts.Link{To: key, Rel: "has"}, contracts.Link{To: key, Rel: "mentions"})
	}
	nodes[projectKey] = contracts.Node{Key: projectKey, Kind: contracts.KindProject, Links: links}
	mem := &tallyMemory{keyedMemory: keyedMemory{nodes: nodes}}

	sg, err := ProjectableMemory(testLogger(), mem).Recall(context.Background(), projectKey, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(mem.recalls); got != 6 {
		t.Fatalf("raw recalls = %d (%v), want 6: the root and each of the 5 notes once", got, mem.recalls)
	}
	if got := len(sg.Edges); got != 10 {
		t.Fatalf("edges = %d, want the 10 links kept", got)
	}
}

func overLinkedProject(root string, targets int) map[string]contracts.Node {
	var links []contracts.Link
	nodes := make(map[string]contracts.Node)
	for i := range targets {
		key := fmt.Sprintf("%s/notes/%03d", root, i)
		nodes[key] = contracts.Node{Key: key, Kind: contracts.KindProject, Title: "note"}
		links = append(links, contracts.Link{To: key, Rel: "has"})
	}
	nodes[root] = contracts.Node{Key: root, Kind: contracts.KindProject, Links: links}
	return nodes
}

func linkBoundWarning(logs *bytes.Buffer) []string {
	for line := range strings.Lines(logs.String()) {
		if strings.Contains(line, "link resolution bound reached") {
			return strings.Fields(line)
		}
	}
	return nil
}

func TestProjectableMemoryRecallBoundsLinkLookupsAndWarns(t *testing.T) {
	mem := &tallyMemory{keyedMemory: keyedMemory{nodes: overLinkedProject(projectKey, maxLinkLookups+44)}}
	var logs bytes.Buffer

	sg, err := ProjectableMemory(obs.NewLogger(&logs, slog.LevelDebug), mem).Recall(context.Background(), projectKey, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(mem.recalls); got != 1+maxLinkLookups {
		t.Fatalf("raw recalls = %d, want %d: the root and one resolution per target up to the bound", got, 1+maxLinkLookups)
	}
	if got := len(sg.Edges); got != maxLinkLookups {
		t.Fatalf("edges = %d, want the first %d targets, the others dropped past the bound", got, maxLinkLookups)
	}
	if fields := linkBoundWarning(&logs); !slices.Contains(fields, "root="+projectKey) || !slices.Contains(fields, "dropped_links=44") {
		t.Fatalf("log = %q, want a warning naming the root and the 44 dropped links", logs.String())
	}
}

func TestProjectableMemoryRecallUnderTheLinkBoundDoesNotWarn(t *testing.T) {
	var logs bytes.Buffer

	sg, err := ProjectableMemory(obs.NewLogger(&logs, slog.LevelDebug), keyedMemory{nodes: overLinkedProject(projectKey, maxLinkLookups)}).Recall(context.Background(), projectKey, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(sg.Edges); got != maxLinkLookups {
		t.Fatalf("edges = %d, want all %d kept", got, maxLinkLookups)
	}
	if fields := linkBoundWarning(&logs); fields != nil {
		t.Fatalf("log = %q, want no warning when no link is dropped", logs.String())
	}
}

func TestProjectableMemoryRecallHidesAHiddenSkillWhateverItsKey(t *testing.T) {
	for _, key := range []string{"agents/alpha/notes/deploy", "agents/alpha/skills/x/", "agents/alpha/skills/a/b"} {
		t.Run(key, func(t *testing.T) {
			world := keyedMemory{
				nodes: map[string]contracts.Node{
					projectKey: {Key: projectKey, Kind: contracts.KindProject, Links: []contracts.Link{{To: key, Rel: "has"}}},
					key:        archivedSkill(key),
				},
				order: []string{key, projectKey},
			}
			assertSkillHidden(t, ProjectableMemory(testLogger(), world), key)
		})
	}
}

func assertSkillHidden(t *testing.T, mem contracts.Memory, key string) {
	t.Helper()
	sg, err := mem.Recall(context.Background(), projectKey, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := linksTo(sg.Edges); len(got) != 0 {
		t.Fatalf("edges to %v, want none: the target is an archived skill outside the walk", got)
	}
	if got := linksTo(sg.Root.Links); len(got) != 0 {
		t.Fatalf("root links to %v, want none: the target is an archived skill", got)
	}
	if _, absent := mem.Recall(context.Background(), key, 0); !errors.Is(absent, fs.ErrNotExist) {
		t.Fatalf("Recall(%q) error = %v, want an absent key (fs.ErrNotExist)", key, absent)
	}
	hits, err := mem.Search(context.Background(), contracts.Query{Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := keysOf(hits), []string{projectKey}; !slices.Equal(got, want) {
		t.Fatalf("searched %v, want %v", got, want)
	}
}

func TestProjectableMemoryRecallKeepsAProjectableSkillWhateverItsKey(t *testing.T) {
	for _, key := range []string{"agents/alpha/notes/deploy", "agents/alpha/skills/a/b"} {
		t.Run(key, func(t *testing.T) {
			world := keyedMemory{nodes: map[string]contracts.Node{
				projectKey: {Key: projectKey, Kind: contracts.KindProject, Links: []contracts.Link{{To: key, Rel: "has"}}},
				key:        learnedNode(key, "Live", "Run make ship."),
			}}

			sg, err := ProjectableMemory(testLogger(), world).Recall(context.Background(), projectKey, 0)
			if err != nil {
				t.Fatal(err)
			}
			if got, want := linksTo(sg.Edges), []string{key}; !slices.Equal(got, want) {
				t.Fatalf("edges to %v, want %v: the skill is projectable", got, want)
			}
		})
	}
}

func TestProjectableMemorySearchWithoutALimitReturnsEveryVisibleNodeInOneCall(t *testing.T) {
	mem := &tallyMemory{keyedMemory: hiddenThenVisibleWorld(2, 3)}

	hits, err := ProjectableMemory(testLogger(), mem).Search(context.Background(), contracts.Query{})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := keysOf(hits), []string{"projects/p/skills/live0", "projects/p/skills/live1", "projects/p/skills/live2"}; !slices.Equal(got, want) {
		t.Fatalf("searched %v, want %v", got, want)
	}
	if mem.searches != 1 {
		t.Fatalf("searches = %d, want 1: without a limit the memory answers in one call", mem.searches)
	}
}

func TestProjectableMemoryRecallResolvesEachSkillTargetOnce(t *testing.T) {
	root := keyedMemory{nodes: map[string]contracts.Node{
		projectKey:   {Key: projectKey, Kind: contracts.KindProject, Links: []contracts.Link{{To: sharedDeploy, Rel: "has"}, {To: sharedDeploy, Rel: "uses"}}},
		sharedDeploy: learnedNode(sharedDeploy, "Shared", "Run make ship."),
	}}
	mem := &tallyMemory{keyedMemory: root}

	if _, err := ProjectableMemory(testLogger(), mem).Recall(context.Background(), projectKey, 0); err != nil {
		t.Fatal(err)
	}
	if got := len(mem.recalls); got != 2 {
		t.Fatalf("raw recalls = %v, want the root and the skill once each", mem.recalls)
	}
}

func TestProjectableMemoryRecallDropsALinkToAnAbsentSkill(t *testing.T) {
	mem := ProjectableMemory(testLogger(), keyedMemory{nodes: map[string]contracts.Node{
		projectKey: {Key: projectKey, Kind: contracts.KindProject, Links: []contracts.Link{{To: "projects/p/skills/gone", Rel: "has"}}},
	}})

	sg, err := mem.Recall(context.Background(), projectKey, 1)
	if err != nil {
		t.Fatalf("Recall error = %v, want a dangling link dropped silently", err)
	}
	if got := linksTo(sg.Edges); len(got) != 0 {
		t.Fatalf("edges to %v, want none for an absent target", got)
	}
	if got := linksTo(sg.Root.Links); len(got) != 0 {
		t.Fatalf("root links to %v, want none for an absent target", got)
	}
}

func TestProjectableMemoryRecallReportsAResolutionFailure(t *testing.T) {
	mem := ProjectableMemory(testLogger(), failingMemory{keyedMemory: keyedMemory{nodes: map[string]contracts.Node{
		projectKey: {Key: projectKey, Kind: contracts.KindProject, Links: []contracts.Link{{To: brokenSkill, Rel: "has"}}},
	}}, failing: brokenSkill})

	_, err := mem.Recall(context.Background(), projectKey, 1)
	if !errors.Is(err, errStoreUnreadable) || !strings.Contains(err.Error(), brokenSkill) {
		t.Fatalf("Recall error = %v, want the resolution failure surfaced under the key %q", err, brokenSkill)
	}
}

func TestProjectableMemorySearchReportsAResolutionFailure(t *testing.T) {
	world := keyedMemory{
		nodes: map[string]contracts.Node{
			projectKey: {Key: projectKey, Kind: contracts.KindProject, Links: []contracts.Link{{To: brokenSkill, Rel: "has"}}},
		},
		order: []string{projectKey},
	}
	mem := ProjectableMemory(testLogger(), failingMemory{keyedMemory: world, failing: brokenSkill})

	_, err := mem.Search(context.Background(), contracts.Query{Limit: 5})
	if !errors.Is(err, errStoreUnreadable) || !strings.Contains(err.Error(), brokenSkill) {
		t.Fatalf("Search error = %v, want the resolution failure surfaced under the key %q", err, brokenSkill)
	}
}

func TestProjectableMemorySearchKeepsAskingWhileTheMemoryHasMore(t *testing.T) {
	mem := &tallyMemory{keyedMemory: hiddenThenVisibleWorld(30, 3)}

	hits, err := ProjectableMemory(testLogger(), mem).Search(context.Background(), contracts.Query{Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := keysOf(hits), []string{"projects/p/skills/live0", "projects/p/skills/live1"}; !slices.Equal(got, want) {
		t.Fatalf("searched %v, want %v", got, want)
	}
	if mem.searches != 5 {
		t.Fatalf("searches = %d, want 5: fetches of 2, 4, 8, 16 and 32 nodes", mem.searches)
	}
}

func TestProjectableMemorySearchStopsAtTheFirstBatchWithLimitVisibleNodes(t *testing.T) {
	mem := &tallyMemory{keyedMemory: hiddenThenVisibleWorld(0, 3)}

	hits, err := ProjectableMemory(testLogger(), mem).Search(context.Background(), contracts.Query{Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 2 {
		t.Fatalf("searched %d nodes, want 2", len(hits))
	}
	if mem.searches != 1 {
		t.Fatalf("searches = %d, want 1 when the first batch already holds the limit", mem.searches)
	}
}

func TestProjectableMemorySearchStopsWhenTheMemoryRunsOut(t *testing.T) {
	mem := &tallyMemory{keyedMemory: hiddenThenVisibleWorld(3, 0)}

	hits, err := ProjectableMemory(testLogger(), mem).Search(context.Background(), contracts.Query{Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 0 {
		t.Fatalf("searched %v, want none", keysOf(hits))
	}
	if mem.searches != 2 {
		t.Fatalf("searches = %d, want 2: the second batch came back short", mem.searches)
	}
}

func TestProjectableMemorySearchTruncatesToTheLimit(t *testing.T) {
	mem := ProjectableMemory(testLogger(), unlimitedMemory{keyedMemory: hiddenThenVisibleWorld(0, 4)})

	hits, err := mem.Search(context.Background(), contracts.Query{Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := keysOf(hits), []string{"projects/p/skills/live0", "projects/p/skills/live1"}; !slices.Equal(got, want) {
		t.Fatalf("searched %v, want the first %d", got, len(want))
	}
}

func TestProjectableMemorySearchStopsAtTheFetchCeiling(t *testing.T) {
	mem := &endlessMemory{}

	hits, err := ProjectableMemory(testLogger(), mem).Search(context.Background(), contracts.Query{Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 0 {
		t.Fatalf("searched %v, want none: every node is hidden", keysOf(hits))
	}
	if want := 9; mem.searches != want {
		t.Fatalf("searches = %d, want %d: fetches double from 2 up to the ceiling of %d", mem.searches, want, maxSearchFetch)
	}
}

func TestProjectableMemorySearchResolvesASharedTargetOnceAcrossBatches(t *testing.T) {
	const shared = "projects/p/skills/shared"
	world := keyedMemory{
		nodes: map[string]contracts.Node{
			archivedOld:          archivedSkill(archivedOld),
			"projects/p/notes/a": {Key: "projects/p/notes/a", Kind: contracts.KindProject, Links: []contracts.Link{{To: shared, Rel: "uses"}}},
			"projects/p/notes/b": {Key: "projects/p/notes/b", Kind: contracts.KindProject, Links: []contracts.Link{{To: shared, Rel: "uses"}}},
			"projects/p/notes/c": {Key: "projects/p/notes/c", Kind: contracts.KindProject},
			shared:               learnedNode(shared, "Shared", "Run make ship."),
		},
		order: []string{archivedOld, "projects/p/notes/a", "projects/p/notes/b", "projects/p/notes/c"},
	}
	mem := &tallyMemory{keyedMemory: world}

	hits, err := ProjectableMemory(testLogger(), mem).Search(context.Background(), contracts.Query{Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := keysOf(hits), []string{"projects/p/notes/a", "projects/p/notes/b"}; !slices.Equal(got, want) {
		t.Fatalf("searched %v, want %v", got, want)
	}
	if got, want := mem.recalls, []string{shared}; !slices.Equal(got, want) {
		t.Fatalf("raw recalls = %v, want %v: the second batch must reuse the first batch's resolution", got, want)
	}
}

func TestProjectableMemorySearchBoundsLinkLookupsForTheWholeSearch(t *testing.T) {
	const visibleNote = "projects/p/notes/v"
	nodes := overLinkedProject(projectKey, maxLinkLookups+44)
	nodes[archivedOld] = archivedSkill(archivedOld)
	nodes[archivedLate] = archivedSkill(archivedLate)
	nodes[visibleNote] = contracts.Node{Key: visibleNote, Kind: contracts.KindProject, Title: "v"}
	mem := &tallyMemory{keyedMemory: keyedMemory{nodes: nodes, order: []string{visibleNote, archivedOld, projectKey, archivedLate}}}
	var logs bytes.Buffer

	hits, err := ProjectableMemory(obs.NewLogger(&logs, slog.LevelDebug), mem).Search(context.Background(), contracts.Query{Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := keysOf(hits), []string{visibleNote, projectKey}; !slices.Equal(got, want) {
		t.Fatalf("searched %v, want %v", got, want)
	}
	if got := len(mem.recalls); got != maxLinkLookups {
		t.Fatalf("raw recalls = %d, want %d: the bound counts the whole search, not each batch", got, maxLinkLookups)
	}
	if got := len(hits[1].Links); got != maxLinkLookups {
		t.Fatalf("%s keeps %d links, want the first %d", projectKey, got, maxLinkLookups)
	}
	fields := linkBoundWarning(&logs)
	if !slices.Contains(fields, "root="+projectKey) || !slices.Contains(fields, "dropped_links=44") {
		t.Fatalf("log = %q, want a warning naming %s, the node whose links were dropped, and the 44 dropped links", logs.String(), projectKey)
	}
}

type reorderingMemory struct {
	keyedMemory

	batches  [][]string
	searches int
}

func (m *reorderingMemory) Search(_ context.Context, q contracts.Query) ([]contracts.Node, error) {
	batch := m.batches[min(m.searches, len(m.batches)-1)]
	m.searches++
	var out []contracts.Node
	for _, key := range batch[:min(q.Limit, len(batch))] {
		out = append(out, m.nodes[key])
	}
	return out, nil
}

func TestProjectableMemorySearchWarnsAboutTheFirstCutNodeOfTheLastBatch(t *testing.T) {
	const (
		earlyHub   = "projects/p/early"
		firstHub   = "projects/p/first"
		secondHub  = "projects/p/second"
		freshNotes = maxLinkLookups + 44
	)
	nodes := overLinkedProject(earlyHub, freshNotes)
	maps.Copy(nodes, overLinkedProject(firstHub, freshNotes))
	maps.Copy(nodes, overLinkedProject(secondHub, freshNotes))
	nodes[archivedOld] = archivedSkill(archivedOld)
	nodes[archivedLate] = archivedSkill(archivedLate)
	mem := &reorderingMemory{keyedMemory: keyedMemory{nodes: nodes}, batches: [][]string{
		{earlyHub, archivedOld},
		{firstHub, archivedOld, archivedLate, secondHub},
	}}
	var logs bytes.Buffer

	hits, err := ProjectableMemory(obs.NewLogger(&logs, slog.LevelDebug), mem).Search(context.Background(), contracts.Query{Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := keysOf(hits), []string{firstHub, secondHub}; !slices.Equal(got, want) {
		t.Fatalf("searched %v, want %v", got, want)
	}
	fields := linkBoundWarning(&logs)
	want := fmt.Sprintf("dropped_links=%d", 2*freshNotes)
	if !slices.Contains(fields, "root="+firstHub) || !slices.Contains(fields, want) {
		t.Fatalf("log = %q, want root=%s and %s: the warning names the first cut node of the batch returned, and counts only that batch", logs.String(), firstHub, want)
	}
}
