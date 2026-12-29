package skilllibrary

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/memory"
)

var (
	errMemoryUnreachable = errors.New("the remote memory is unreachable")
	errNoMemory          = errors.New("this machine has no memory")
)

type watchedMemory struct {
	memory.Memory

	mu       sync.Mutex
	nodes    []memory.Node
	failures int
	failure  error
	borrowed int
}

func (m *watchedMemory) add(node memory.Node) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nodes = append(m.nodes, node)
}

func (m *watchedMemory) Search(context.Context, memory.Query) ([]memory.Node, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.nodes), nil
}

func (m *watchedMemory) lend(_ context.Context, use func(memory.Memory) (contracts.Result, error)) (contracts.Result, error) {
	m.borrowed++
	if m.failures > 0 {
		m.failures--
		return contracts.Result{}, m.failure
	}
	return use(m)
}

type announcedSkills struct {
	lines []string
}

func (a *announcedSkills) watching(mem *watchedMemory) *Watch {
	return NewWatch(WatchNeeds{
		Lend:     mem.lend,
		NoMemory: func(err error) bool { return errors.Is(err, errNoMemory) },
		Announce: func(notice contracts.Notice) {
			a.lines = append(a.lines, fmt.Sprintf("%v %v", notice.Code, notice.Args[0].Value()))
		},
	})
}

func (a *announcedSkills) require(t *testing.T, keys ...string) {
	t.Helper()
	var want []string
	for _, key := range keys {
		want = append(want, fmt.Sprintf("%v %s", contracts.CodeSkillPending, key))
	}
	if !slices.Equal(a.lines, want) {
		t.Fatalf("announced %q, want %q", a.lines, want)
	}
}

func skillIn(state, key string) memory.Node {
	return memory.Node{Key: key, Kind: memory.KindSkill, Meta: map[string]string{memory.MetaState: state}}
}

func runWatch(t *testing.T, watch *Watch, meanwhile func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	var watching sync.WaitGroup
	watching.Go(func() { watch.Run(ctx) })
	meanwhile()
	cancel()
	watching.Wait()
}

func TestSkillPendingAnnouncesOnlyNewUnapprovedActiveSkills(t *testing.T) {
	announced := &announcedSkills{}
	watch := announced.watching(&watchedMemory{})
	existing, fresh, approved := skillIn(memory.StateActive, "skill/existing"), skillIn(memory.StateActive, "skill/fresh"), skillIn(memory.StateActive, "skill/approved")
	approved.Meta[memory.MetaApproved] = "true"

	watch.observe([]memory.Node{existing})
	announced.require(t)
	watch.observe([]memory.Node{existing, fresh, approved})
	announced.require(t, "skill/fresh")
}

func TestSkillPendingIsSilentForAFreshSkillThatIsNotActive(t *testing.T) {
	announced := &announcedSkills{}
	watch := announced.watching(&watchedMemory{})
	watch.observe(nil)
	watch.observe([]memory.Node{skillIn(memory.StateStale, "skill/stale")})
	announced.require(t)
}

func TestSkillPendingAnnouncesASkillCreatedBeforeTheFirstInterval(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		announced := &announcedSkills{}
		mem := &watchedMemory{nodes: []memory.Node{skillIn(memory.StateActive, "skill/existing")}}
		runWatch(t, announced.watching(mem), func() {
			time.Sleep(time.Minute)
			mem.add(skillIn(memory.StateActive, "skill/fresh"))
			time.Sleep(watchEvery)
		})
		announced.require(t, "skill/fresh")
	})
}

func TestTheSkillWatchOutlivesAnUnreachableMemory(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		announced := &announcedSkills{}
		mem := &watchedMemory{failures: 1, failure: errMemoryUnreachable}
		runWatch(t, announced.watching(mem), func() {
			time.Sleep(watchEvery + time.Minute)
			mem.add(skillIn(memory.StateActive, "skill/fresh"))
			time.Sleep(watchEvery)
		})
		announced.require(t, "skill/fresh")
	})
}

func TestTheSkillWatchStopsOnAMachineWithoutMemory(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		announced := &announcedSkills{}
		mem := &watchedMemory{failures: 1, failure: errNoMemory}
		runWatch(t, announced.watching(mem), func() { time.Sleep(3 * watchEvery) })
		if mem.borrowed != 1 {
			t.Fatalf("borrowed the memory %d times, want once: there is none to watch", mem.borrowed)
		}
		announced.require(t)
	})
}
