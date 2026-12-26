package host

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const remoteSkillKey = "skill/from-the-remote-vault"

func remoteVault() *fakeMemory {
	return &fakeMemory{nodes: map[string]contracts.Node{
		remoteSkillKey: {Key: remoteSkillKey, Kind: contracts.KindSkill, Title: "from-the-remote-vault", Body: "Run make ship.", Meta: map[string]string{contracts.MetaState: contracts.StateActive}},
	}}
}

type countedDials struct {
	*RemoteMemory

	dials *atomic.Int32
}

func countedRemoteMemory(t *testing.T, natsURL string) countedDials {
	t.Helper()
	resolver := newResolver(clitext.NewMessages(), true, natsURL)
	resolver.SetAnnounceKey(testAnnounceKey(t))
	resolver.settle = quickSettle
	resolver.SetLogger(slog.New(slog.DiscardHandler))
	var dials atomic.Int32
	resolver.dialMemory = func(ctx context.Context) (contracts.Memory, error) {
		dials.Add(1)
		return resolver.dialRemoteMemoryOnce(ctx)
	}
	remote := remoteMemoryOf(resolver)
	t.Cleanup(func() {
		if err := remote.Close(); err != nil {
			t.Errorf("close the remote memory: %v", err)
		}
	})
	return countedDials{RemoteMemory: remote, dials: &dials}
}

func remoteMemoryOf(resolver *Resolver) *RemoteMemory {
	return NewRemoteMemory(clitext.NewMessages(), func() (*Resolver, error) { return resolver, nil })
}

func unreachableRemoteMemory(cause error) *RemoteMemory {
	resolver := newResolver(clitext.NewMessages(), true, "")
	resolver.SetLogger(slog.New(slog.DiscardHandler))
	resolver.retryAttempts = 1
	resolver.dialMemory = func(context.Context) (contracts.Memory, error) { return nil, cause }
	return remoteMemoryOf(resolver)
}

func registerLocalMemoryTrap(t *testing.T) *atomic.Int32 {
	t.Helper()
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	var opened atomic.Int32
	contracts.Default.Register(contracts.Plugin{
		Manifest: contracts.Manifest{Kind: "local-memory", Category: contracts.CategoryMemory},
		Memory: func(context.Context, contracts.PluginConfig) (contracts.Memory, error) {
			opened.Add(1)
			return &fakeMemory{nodes: make(map[string]contracts.Node)}, nil
		},
	})
	return &opened
}

type memoryPath struct {
	name string
	run  func(t *testing.T, source memorySource) (string, error)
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

func searchThroughTheMemoryVerb(t *testing.T, source memorySource) (string, error) {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountMemoryFamily(reg, clitext.NewMessages(), fixedLanguage(i18n.English), nil, source); err != nil {
		t.Fatal(err)
	}
	return dispatchText(WithLocalOperator(t.Context()), reg, []string{"memory", "search", "--text", "vault"})
}

func listThroughTheSkillVerb(t *testing.T, source memorySource) (string, error) {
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

func searchThroughAPluginVerb(t *testing.T, source memorySource) (string, error) {
	t.Helper()
	reg := memoryRegistry(t)
	if err := mountPluginMemoryCommands(reg, clitext.NewMessages(), []contracts.Plugin{probingPlugin(t)}, source); err != nil {
		t.Fatal(err)
	}
	return dispatchText(t.Context(), reg, []string{"memory", "probe"})
}

func searchThroughTheSkillWatch(t *testing.T, source memorySource) (string, error) {
	t.Helper()
	notices, _ := recordedNotices()
	hits, err := newSkillWatch(source, notices).search(t.Context())
	if err != nil {
		return "", err
	}
	return joinedKeys(hits), nil
}

func recallThroughAOneShotTurn(t *testing.T, source memorySource) (string, error) {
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
	_, err := runOneShotSeedIDWithRuntime(t.Context(), store, "solo", "tâche", newTurnID(), oneShotSeedRuntime{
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

func TestEveryMemoryPathReadsTheRemoteVault(t *testing.T) {
	natsURL, _ := startRemoteMemory(t, remoteVault())
	for _, path := range memoryPaths() {
		t.Run(path.name, func(t *testing.T) {
			opened := registerLocalMemoryTrap(t)
			got, err := path.run(t, countedRemoteMemory(t, natsURL))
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
	cause := errors.New("nobody announced a memory")
	for _, path := range memoryPaths() {
		t.Run(path.name, func(t *testing.T) {
			opened := registerLocalMemoryTrap(t)
			_, err := path.run(t, unreachableRemoteMemory(cause))
			if n := opened.Load(); n != 0 {
				t.Errorf("the local memory was opened %d time(s), want 0", n)
			}
			if err == nil {
				t.Fatal("an unreachable remote memory was not reported")
			}
			for lang, want := range map[i18n.Language]string{i18n.English: "remote memory unavailable", i18n.French: "mémoire distante indisponible"} {
				if got := LocalizeError(clitext.NewMessages(), lang, err).Error(); !strings.Contains(got, want) {
					t.Errorf("told %q in %v, want it to name %q", got, lang, want)
				}
			}
		})
	}
}

func borrowOnce(t *testing.T, source memorySource) string {
	t.Helper()
	mem, release, err := source.borrow(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := release.Close(); err != nil {
			t.Error(err)
		}
	}()
	return firstKey(t.Context(), t, mem)
}

func TestSeveralBorrowersShareOneConnection(t *testing.T) {
	registerLocalMemoryTrap(t)
	natsURL, _ := startRemoteMemory(t, remoteVault())
	remote := countedRemoteMemory(t, natsURL)
	for range 3 {
		borrowOnce(t, remote)
	}
	if n := remote.dials.Load(); n != 1 {
		t.Fatalf("the remote memory was dialled %d times for three borrowers, want 1", n)
	}
}

func TestARestartedRemoteMemoryIsReachedAtItsNewAddress(t *testing.T) {
	registerLocalMemoryTrap(t)
	natsURL := startNATS(t)
	stop := announceMemory(t, natsURL, remoteVault())
	defer stop()
	remote := countedRemoteMemory(t, natsURL)
	borrowOnce(t, remote)

	stop()
	restarted := &fakeMemory{nodes: map[string]contracts.Node{"skill/after": {Key: "skill/after", Kind: contracts.KindSkill}}}
	t.Cleanup(announceMemory(t, natsURL, restarted))

	if got := borrowOnce(t, remote); got != "skill/after" {
		t.Fatalf("read %q after the restart, want what the restarted memory holds", got)
	}
	if n := remote.dials.Load(); n < 2 {
		t.Fatalf("the remote memory was dialled %d time(s), want another dial after the restart", n)
	}
}

func TestADroppedConnectionClosesAfterItsLastBorrower(t *testing.T) {
	mem := newCloseGuardMemory()
	link := newMemoryLink(mem)
	first, second := link.lend(), link.lend()
	link.retire()
	for range 2 {
		if err := first.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if n := mem.closeCalls.Load(); n != 0 {
		t.Fatalf("the connection was closed %d time(s) under its second borrower, want 0", n)
	}
	if err := second.Close(); err != nil {
		t.Fatal(err)
	}
	if n := mem.closeCalls.Load(); n != 1 {
		t.Fatalf("the connection was closed %d time(s) after its last borrower, want 1", n)
	}
}

func TestTheDaemonClosesTheRemoteMemoryWhenItStops(t *testing.T) {
	resetWebhookCapture(t)
	t.Setenv("HERRSCHER_WEBHOOK_ADDR", "")
	stateDir := t.TempDir()
	statePath := filepath.Join(stateDir, "state.json")
	if err := os.WriteFile(statePath, []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	mem := newCloseGuardMemory()
	remote := unreachableRemoteMemory(errors.New("unused"))
	remote.link = newMemoryLink(mem)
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

func TestAMemoryThatDoesNotAnswerIsDialledAgain(t *testing.T) {
	registerLocalMemoryTrap(t)
	silent := &silentMemory{closeGuardMemory: newCloseGuardMemory()}
	offered := []contracts.Memory{silent, remoteVault()}
	resolver := newResolver(clitext.NewMessages(), true, "")
	resolver.SetLogger(slog.New(slog.DiscardHandler))
	resolver.sleep = func(time.Duration) <-chan time.Time { return time.After(0) }
	resolver.dialMemory = func(context.Context) (contracts.Memory, error) {
		mem := offered[0]
		offered = offered[1:]
		return mem, nil
	}
	if got := borrowOnce(t, remoteMemoryOf(resolver)); got != remoteSkillKey {
		t.Fatalf("read %q, want the memory that answers", got)
	}
	if n := silent.closeCalls.Load(); n != 1 {
		t.Fatalf("the silent connection was closed %d time(s), want 1", n)
	}
}

type silentMemory struct {
	*closeGuardMemory
}

func (*silentMemory) Recall(context.Context, string, int) (contracts.Subgraph, error) {
	return contracts.Subgraph{}, status.Error(codes.Unavailable, "connection refused")
}

func TestBorrowersWaitingOnTheSameDialShareItsFailure(t *testing.T) {
	registerLocalMemoryTrap(t)
	synctest.Test(t, func(t *testing.T) {
		var dials atomic.Int32
		resolver := newResolver(clitext.NewMessages(), true, "")
		resolver.SetLogger(slog.New(slog.DiscardHandler))
		resolver.retryAttempts = 1
		resolver.dialMemory = func(context.Context) (contracts.Memory, error) {
			dials.Add(1)
			time.Sleep(time.Second)
			return nil, errors.New("nobody announced a memory")
		}
		remote := remoteMemoryOf(resolver)
		var waiting sync.WaitGroup
		for range 3 {
			waiting.Go(func() {
				if _, _, err := remote.borrow(t.Context()); err == nil {
					t.Error("an unreachable remote memory was lent")
				}
			})
		}
		waiting.Wait()
		if n := dials.Load(); n != 1 {
			t.Fatalf("three borrowers that waited together dialled %d times, want 1", n)
		}
		time.Sleep(time.Second)
		if _, _, err := remote.borrow(t.Context()); err == nil || dials.Load() != 2 {
			t.Fatalf("a later borrower got err = %v after %d dials, want a dial of its own", err, dials.Load())
		}
	})
}

func TestACallCutByTheRemoteMemoryIsToldInBothLanguages(t *testing.T) {
	registerLocalMemoryTrap(t)
	resolver := newResolver(clitext.NewMessages(), true, "")
	resolver.dialMemory = func(context.Context) (contracts.Memory, error) { return remoteVault(), nil }
	_, err := lendMemory(remoteMemoryOf(resolver))(t.Context(), func(contracts.Memory) (contracts.Result, error) {
		return contracts.Result{}, status.Error(codes.Unavailable, "transport is closing")
	})
	for lang, want := range map[i18n.Language]string{i18n.English: "stopped answering", i18n.French: "a cessé de répondre"} {
		if got := LocalizeError(clitext.NewMessages(), lang, err).Error(); !strings.Contains(got, want) {
			t.Errorf("told %q in %v, want it to say %q", got, lang, want)
		}
	}
}

type recoveringMemory struct {
	heldMemory

	failures int
}

func (r *recoveringMemory) borrow(ctx context.Context) (contracts.Memory, io.Closer, error) {
	if r.failures > 0 {
		r.failures--
		return nil, nil, errors.New("the remote memory is unreachable")
	}
	return r.heldMemory.borrow(ctx)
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
