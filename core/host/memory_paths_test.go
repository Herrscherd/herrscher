package host

import (
	"context"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/compaction"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/memorylink"
)

const remoteSkillKey = "skill/from-the-remote-vault"

func remoteVault() *fakeMemory {
	return &fakeMemory{nodes: map[string]contracts.Node{
		remoteSkillKey: {Key: remoteSkillKey, Kind: contracts.KindSkill, Title: "from-the-remote-vault", Body: "Run make ship.", Meta: map[string]string{contracts.MetaState: contracts.StateActive}},
	}}
}

func unreachableRemoteMemory() *memorylink.Remote {
	return memorylink.NewRemote(clitext.NewMessages(), func() (*memorylink.Resolver, error) { return nil, memorylink.ErrNATSNeedsTLSURL })
}

type memoryPath struct {
	name string
	run  func(t *testing.T, source memorylink.Source) (string, error)
}

func memoryPaths() []memoryPath {
	return []memoryPath{
		{name: "memory verb", run: searchThroughTheMemoryVerb},
		{name: "skill verb", run: listThroughTheSkillVerb},
		{name: "plugin verb", run: searchThroughAPluginVerb},
		{name: "skill watch", run: searchThroughTheSkillWatch},
		{name: "one-shot turn", run: recallThroughAOneShotTurn},
	}
}

func searchThroughTheMemoryVerb(t *testing.T, source memorylink.Source) (string, error) {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountMemoryFamily(reg, clitext.NewMessages(), fixedLanguage(i18n.English), nil, source); err != nil {
		t.Fatal(err)
	}
	return dispatchText(WithLocalOperator(t.Context()), reg, []string{"memory", "search", "--text", "vault"})
}

func listThroughTheSkillVerb(t *testing.T, source memorylink.Source) (string, error) {
	t.Helper()
	node, err := skillFamily(clitext.NewMessages(), fixedLanguage(i18n.English), skillTestStore(t), source)
	if err != nil {
		t.Fatal(err)
	}
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := reg.MountNative(node); err != nil {
		t.Fatal(err)
	}
	return dispatchText(WithLocalOperator(t.Context()), reg, []string{"skill", "list"})
}

func probingPlugin(t *testing.T) contracts.Plugin {
	t.Helper()
	return memoryPlugin(func(lend contracts.MemoryLender) ([]contracts.FamilyNode, error) {
		probe := func(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
			return lend(ctx, func(mem contracts.Memory) (contracts.Result, error) {
				return contracts.DataResult(firstKey(ctx, t, mem)), nil
			})
		}
		return []contracts.FamilyNode{contracts.Family(mustName(t, "memory"), contracts.RoleOperator, contracts.Leaf(mustName(t, "probe"), contracts.EffectRead, probe).Access(contracts.ResourceConnection))}, nil
	})
}

func searchThroughAPluginVerb(t *testing.T, source memorylink.Source) (string, error) {
	t.Helper()
	reg := memoryRegistry(t)
	if err := mountPluginMemoryCommands(reg, clitext.NewMessages(), []contracts.Plugin{probingPlugin(t)}, source); err != nil {
		t.Fatal(err)
	}
	return dispatchText(t.Context(), reg, []string{"memory", "probe"})
}

func searchThroughTheSkillWatch(t *testing.T, source memorylink.Source) (string, error) {
	t.Helper()
	notices, _ := recordedNotices()
	hits, err := newSkillWatch(source, notices).search(t.Context())
	if err != nil {
		return "", err
	}
	return joinedKeys(hits), nil
}

func recallThroughAOneShotTurn(t *testing.T, source memorylink.Source) (string, error) {
	t.Helper()
	var seen string
	contracts.Default.Register(contracts.Plugin{
		Manifest: contracts.Manifest{Kind: "reading-orchestrator", Category: contracts.CategoryOrchestrator},
		Orchestrator: func(ctx context.Context, _ contracts.PluginConfig, mem contracts.Memory) (contracts.Orchestrator, error) {
			seen = firstKey(ctx, t, mem)
			return &consolidateSpy{}, nil
		},
	})
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := store.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "solo", ChannelID: "channel", Incarnation: "solo"}, nil); err != nil {
		t.Fatal(err)
	}
	_, err := runOneShotSeedIDWithRuntime(t.Context(), store, "solo", "tâche", turn.NewID(), oneShotSeedRuntime{
		asked:    seedDesk(t),
		persists: newPersistWrites(),
		messages: clitext.NewMessages(),
		memories: source,
		warnings: io.Discard,
		backend: func(context.Context, state.Session) (contracts.Backend, error) {
			return seedBackend{reply: "réponse"}, nil
		},
	})
	return seen, err
}

func TestEveryMemoryPathReadsTheRemoteVault(t *testing.T) {
	for _, path := range memoryPaths() {
		t.Run(path.name, func(t *testing.T) {
			opened := registerLocalMemoryTrap(t)
			got, err := path.run(t, heldMemory{remoteVault()})
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(got, "from-the-remote-vault") {
				t.Errorf("read %q, want the skill the remote vault holds", got)
			}
			if n := opened.Load(); n != 0 {
				t.Errorf("the local memory was opened %d time(s), want 0", n)
			}
		})
	}
}

func TestNoMemoryPathFallsBackOnTheLocalVault(t *testing.T) {
	for _, path := range memoryPaths() {
		t.Run(path.name, func(t *testing.T) {
			opened := registerLocalMemoryTrap(t)
			_, err := path.run(t, unreachableRemoteMemory())
			if n := opened.Load(); n != 0 {
				t.Errorf("the local memory was opened %d time(s), want 0", n)
			}
			if err == nil {
				t.Fatal("an unreachable remote memory was not reported")
			}
			for lang, want := range map[i18n.Language]string{i18n.English: "a NATS server off this machine needs", i18n.French: "un serveur NATS hors de cette machine demande"} {
				if got := LocalizeError(clitext.NewMessages(), lang, err).Error(); !strings.Contains(got, want) {
					t.Errorf("told %q in %v, want it to name %q", got, lang, want)
				}
			}
		})
	}
}

func TestTheDaemonClosesTheRemoteMemoryWhenItStops(t *testing.T) {
	t.Setenv("HERRSCHER_WEBHOOK_ADDR", "")
	stateDir := t.TempDir()
	statePath := filepath.Join(stateDir, "state.json")
	if err := os.WriteFile(statePath, []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	mem := newCloseGuardMemory()
	registerPlugins(t, []contracts.Plugin{{
		Manifest: contracts.Manifest{Kind: "guarded-memory", Category: contracts.CategoryMemory},
		Memory:   func(context.Context, contracts.PluginConfig) (contracts.Memory, error) { return mem, nil },
	}})
	remote := memorylink.NewRemote(clitext.NewMessages(), func() (*memorylink.Resolver, error) {
		return memorylink.NewResolver(memorylink.Settings{Messages: clitext.NewMessages(), Log: discardLogger()})
	})
	_, release, err := remote.Borrow(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := release.Close(); err != nil {
		t.Fatal(err)
	}
	if mem.closed.Load() {
		t.Fatal("the connection was closed while the daemon keeps it")
	}
	options := Options{
		Runtime:      testRuntime(t),
		StatePath:    statePath,
		ConfigPath:   filepath.Join(stateDir, "config.json"),
		Warnings:     io.Discard,
		RemoteMemory: remote,
	}
	if err := serveHub(t.Context(), clitext.NewMessages(), nil, nil, options, time.Now, time.Second); err == nil {
		t.Fatal("the daemon served an unreadable state")
	}
	if !mem.closed.Load() {
		t.Fatal("the daemon stopped without closing its connection to the remote memory")
	}
}

type recoveringMemory struct {
	heldMemory

	failures int
}

func (r *recoveringMemory) Borrow(ctx context.Context) (contracts.Memory, io.Closer, error) {
	if r.failures > 0 {
		r.failures--
		return nil, nil, errors.New("the remote memory is unreachable")
	}
	return r.heldMemory.Borrow(ctx)
}

func TestTheSkillWatchOutlivesAnUnreachableMemory(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		notices, got := recordedNotices()
		mem := &skillsInMemory{}
		ctx, cancel := context.WithCancel(t.Context())
		var watching sync.WaitGroup
		watching.Go(func() {
			newSkillWatch(&recoveringMemory{heldMemory: heldMemory{mem}, failures: 1}, notices).run(ctx)
		})
		time.Sleep(skillWatchEvery + time.Minute)
		mem.add(contracts.Node{Key: "skill/fresh", Kind: contracts.KindSkill, Meta: map[string]string{contracts.MetaState: contracts.StateActive}})
		time.Sleep(skillWatchEvery)
		cancel()
		watching.Wait()
		if len(*got) != 1 {
			t.Fatalf("skill notices = %d, want 1 for the skill created once the memory answered: %+v", len(*got), *got)
		}
	})
}

func firstKey(ctx context.Context, t *testing.T, mem contracts.Memory) string {
	t.Helper()
	if mem == nil {
		return ""
	}
	hits, err := mem.Search(ctx, contracts.Query{Kinds: []contracts.NodeKind{contracts.KindSkill}})
	if err != nil {
		t.Errorf("search: %v", err)
	}
	return joinedKeys(hits)
}

func joinedKeys(nodes []contracts.Node) string {
	keys := make([]string, len(nodes))
	for index := range nodes {
		keys[index] = nodes[index].Key
	}
	return strings.Join(keys, " ")
}

func TestTheDaemonStartsAPluginHostUnlessAnotherOneIsNamed(t *testing.T) {
	remote := unreachableRemoteMemory()
	cases := map[string]struct {
		options Options
		want    bool
	}{
		"local memory":        {Options{}, false},
		"remote by default":   {Options{RemoteMemory: remote}, true},
		"named plugin-host":   {Options{RemoteMemory: remote, MemoryInstance: "memory-far"}, false},
		"name without remote": {Options{MemoryInstance: "memory-far"}, false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := tc.options.startsPluginHost(); got != tc.want {
				t.Fatalf("startsPluginHost = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestADaemonWithItsLocalMemoryHasNoRemoteOneToAsk(t *testing.T) {
	needs := Options{}.healthNeeds(healthSources{messages: clitext.NewMessages(), compaction: &compaction.Policy{}})
	if needs.RemoteMemory != nil {
		t.Fatal("a daemon that runs its own memory asks for a remote one")
	}
}

func TestHealthRepeatsWhatTheRemoteMemoryTellsOfItself(t *testing.T) {
	params := clitext.Params{clitext.ParamInstance: "memory-far"}
	got := remoteMemoryHealth(memorylink.Serving{Instance: "memory-0", Addr: "127.0.0.1:7000", Reason: &memorylink.Reason{Key: clitext.RemoteNoInstance, Params: params, Cause: "connection refused"}})
	if got.Instance != "memory-0" || got.Addr != "127.0.0.1:7000" {
		t.Errorf("told %+v, want the instance and the address of the memory", got)
	}
	if got.Reason == nil || got.Reason.Key != clitext.RemoteNoInstance || got.Reason.Cause != "connection refused" || !maps.Equal(got.Reason.Params, params) {
		t.Errorf("told the reason %+v, want the one the memory gives", got.Reason)
	}
	if quiet := remoteMemoryHealth(memorylink.Serving{Instance: "memory-0"}); quiet.Reason != nil {
		t.Errorf("a memory that serves is told to refuse for %+v", quiet.Reason)
	}
}

func TestTheDaemonAsksItsRemoteMemoryForItsHealth(t *testing.T) {
	needs := Options{RemoteMemory: unreachableRemoteMemory()}.healthNeeds(healthSources{messages: clitext.NewMessages(), compaction: &compaction.Policy{}})
	if told := needs.RemoteMemory(t.Context()); told.Reason == nil || told.Reason.Key != clitext.HostFaultNatsNeedsTLSURL {
		t.Fatalf("told %+v, want why the remote memory is unreachable", told)
	}
}
