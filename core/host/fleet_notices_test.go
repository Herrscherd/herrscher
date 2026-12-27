package host

import (
	"context"
	"io"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/sshtest"
	"github.com/Herrscherd/herrscher/core/usage"
)

type recordedNotice struct {
	contracts.Notice

	session string
}

func recordedNotices() (*sessionNotices, *[]recordedNotice) {
	var got []recordedNotice
	notices := &sessionNotices{}
	notices.bind(func(session string, event contracts.Event) {
		if event.Notice != nil {
			got = append(got, recordedNotice{Notice: *event.Notice, session: session})
		}
	})
	return notices, &got
}

func requireFleetNotices(t *testing.T, got []recordedNotice) {
	t.Helper()
	for _, notice := range got {
		if notice.session != "" {
			t.Fatalf("notice %v session = %q, want a fleet notice without a session", notice.Code, notice.session)
		}
	}
}

func TestAHostThatDropsIsANoticeOfTheWholeFleet(t *testing.T) {
	sshtest.Install(t, "exit 255")
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	up, seen := true, time.Now()
	if err := store.AddHost(pinnedForTest(fleet.Host{Name: "alpha", SSH: "me@alpha", Reachable: &up, ReachableAt: &seen})); err != nil {
		t.Fatal(err)
	}
	notices, got := recordedNotices()

	newHostWatch(store, testHostDialer(testRuntime(t)), notices).hosts.Round(t.Context())

	if len(*got) != 1 {
		t.Fatalf("host notices = %+v, want one", *got)
	}
	requireFleetNotices(t, *got)
	if notice := (*got)[0]; notice.Code != contracts.CodeHostOffline || len(notice.Args) != 1 || notice.Args[0].Name() != "Host" {
		t.Fatalf("notice = %+v, want the host that dropped", notice)
	}
}

func TestQuotaLowIsAnnouncedOncePerWindowReset(t *testing.T) {
	notices, got := recordedNotices()
	watch := newQuotaWatch(nil, notices)
	reset := time.Date(2026, time.December, 18, 12, 0, 0, 0, time.UTC)
	low := usage.AccountLimits{
		Vendor:  "vendora",
		Account: "main",
		Status:  usage.LimitsReady,
		Limits:  []contracts.Limit{{Window: contracts.LimitFiveHour, UsedPercent: 95, ResetsAt: reset}},
	}
	nextWindow := usage.AccountLimits{
		Vendor:  "vendora",
		Account: "main",
		Status:  usage.LimitsReady,
		Limits:  []contracts.Limit{{Window: contracts.LimitFiveHour, UsedPercent: 92, ResetsAt: reset.Add(5 * time.Hour)}},
	}
	belowThreshold := usage.AccountLimits{
		Vendor:  "vendora",
		Account: "main",
		Status:  usage.LimitsReady,
		Limits:  []contracts.Limit{{Window: contracts.LimitFiveHour, UsedPercent: 89, ResetsAt: reset.Add(10 * time.Hour)}},
	}

	watch.observe([]usage.AccountLimits{low})
	watch.observe([]usage.AccountLimits{low})
	watch.observe([]usage.AccountLimits{belowThreshold})
	watch.observe([]usage.AccountLimits{nextWindow})
	watch.observe([]usage.AccountLimits{nextWindow})

	if len(*got) != 2 {
		t.Fatalf("quota notices = %d, want 2 (one per window): %+v", len(*got), *got)
	}
	requireFleetNotices(t, *got)
	for _, notice := range *got {
		if notice.Code != contracts.CodeQuotaLow {
			t.Fatalf("notice code = %v, want CodeQuotaLow", notice.Code)
		}
	}
}

func TestSkillPendingAnnouncesOnlyNewUnapprovedActiveSkills(t *testing.T) {
	notices, got := recordedNotices()
	watch := newSkillWatch(nil, notices)
	existing := contracts.Node{Key: "skill/existing", Kind: contracts.KindSkill, Meta: map[string]string{contracts.MetaState: contracts.StateActive}}
	fresh := contracts.Node{Key: "skill/fresh", Kind: contracts.KindSkill, Meta: map[string]string{contracts.MetaState: contracts.StateActive}}
	approved := contracts.Node{Key: "skill/approved", Kind: contracts.KindSkill, Meta: map[string]string{contracts.MetaState: contracts.StateActive, contracts.MetaApproved: "true"}}

	watch.observe([]contracts.Node{existing})
	if len(*got) != 0 {
		t.Fatalf("skills present at start notices = %d, want 0 (baseline)", len(*got))
	}

	watch.observe([]contracts.Node{existing, fresh, approved})

	if len(*got) != 1 {
		t.Fatalf("skill notices = %d, want 1 (only the fresh unapproved skill): %+v", len(*got), *got)
	}
	if (*got)[0].Code != contracts.CodeSkillPending {
		t.Fatalf("notice code = %v, want CodeSkillPending", (*got)[0].Code)
	}
}

func TestSkillPendingIsSilentForAFreshSkillThatIsNotActive(t *testing.T) {
	notices, got := recordedNotices()
	watch := newSkillWatch(nil, notices)
	watch.observe(nil)
	stale := contracts.Node{Key: "skill/stale", Kind: contracts.KindSkill, Meta: map[string]string{contracts.MetaState: contracts.StateStale}}

	watch.observe([]contracts.Node{stale})

	if len(*got) != 0 {
		t.Fatalf("skill notices for a fresh skill that is not active = %d, want 0: %+v", len(*got), *got)
	}
}

type skillsInMemory struct {
	contracts.Memory

	mu    sync.Mutex
	nodes []contracts.Node
}

func (m *skillsInMemory) add(node contracts.Node) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nodes = append(m.nodes, node)
}

func (m *skillsInMemory) Search(context.Context, contracts.Query) ([]contracts.Node, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]contracts.Node(nil), m.nodes...), nil
}

type heldMemory struct {
	mem contracts.Memory
}

func (h heldMemory) Borrow(context.Context) (contracts.Memory, io.Closer, error) {
	return h.mem, io.NopCloser(nil), nil
}

func (heldMemory) Explain(cause error) error { return cause }

func TestSkillPendingAnnouncesASkillCreatedBeforeTheFirstInterval(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		notices, got := recordedNotices()
		mem := &skillsInMemory{nodes: []contracts.Node{{Key: "skill/existing", Kind: contracts.KindSkill, Meta: map[string]string{contracts.MetaState: contracts.StateActive}}}}
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() {
			defer close(done)
			newSkillWatch(heldMemory{mem}, notices).run(ctx)
		}()

		time.Sleep(time.Minute)
		mem.add(contracts.Node{Key: "skill/fresh", Kind: contracts.KindSkill, Meta: map[string]string{contracts.MetaState: contracts.StateActive}})
		time.Sleep(skillWatchEvery)
		cancel()
		<-done

		if len(*got) != 1 {
			t.Fatalf("skill notices = %d, want 1 for the skill created after start: %+v", len(*got), *got)
		}
		requireFleetNotices(t, *got)
		if (*got)[0].Code != contracts.CodeSkillPending {
			t.Fatalf("notice code = %v, want CodeSkillPending", (*got)[0].Code)
		}
	})
}

type stoppableWatch struct{ done *atomic.Bool }

func (w stoppableWatch) run(ctx context.Context) {
	<-ctx.Done()
	w.done.Store(true)
}

func TestFleetWatchesAreJoinedWhenStopped(t *testing.T) {
	var done atomic.Bool
	stop := startFleetWatches(t.Context(), stoppableWatch{done: &done})

	stop()

	if !done.Load() {
		t.Fatal("stop returned before the fleet watch exited")
	}
}
