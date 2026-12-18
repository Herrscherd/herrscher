package host

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/state"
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

func newFleetState(t *testing.T) *state.State {
	t.Helper()
	return newFleetStateAt(t, filepath.Join(t.TempDir(), "state.json"))
}

func newFleetStateAt(t *testing.T, path string) *state.State {
	t.Helper()
	st, err := state.LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddHost(state.Host{Name: "alpha"}); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestHostOfflineIsAnnouncedOnlyOnEachDrop(t *testing.T) {
	answers := []bool{true, false, false, true, false}
	var round int
	reach := func(context.Context, state.Host) bool {
		answer := answers[round]
		round++
		return answer
	}
	notices, got := recordedNotices()
	watch := newHostWatch(newFleetState(t), reach, notices)

	for range answers {
		watch.round(t.Context())
	}

	if len(*got) != 2 {
		t.Fatalf("host offline notices = %d, want 2 (one per drop, none while it stays down): %+v", len(*got), *got)
	}
	requireFleetNotices(t, *got)
	for _, notice := range *got {
		if notice.Code != contracts.CodeHostOffline {
			t.Fatalf("notice code = %v, want CodeHostOffline", notice.Code)
		}
	}
}

func TestHostOfflineIsAnnouncedAfterAManualHostCheckRecordedItDown(t *testing.T) {
	answers := []bool{true, false}
	var round int
	reach := func(context.Context, state.Host) bool {
		answer := answers[round]
		round++
		return answer
	}
	notices, got := recordedNotices()
	store := newFleetState(t)
	watch := newHostWatch(store, reach, notices)

	watch.round(t.Context())
	manual := hostProbe{reachable: false}
	if _, err := store.UpdateHost("alpha", manual.apply); err != nil {
		t.Fatal(err)
	}
	watch.round(t.Context())

	if len(*got) != 1 {
		t.Fatalf("host offline notices after a manual check = %d, want 1: %+v", len(*got), *got)
	}
	requireFleetNotices(t, *got)
	if (*got)[0].Code != contracts.CodeHostOffline {
		t.Fatalf("notice code = %v, want CodeHostOffline", (*got)[0].Code)
	}
}

func TestHostOfflineIsAnnouncedAgainAfterAManualCheckSawItUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		answers := []bool{false, false}
		var round int
		reach := func(context.Context, state.Host) bool {
			answer := answers[round]
			round++
			return answer
		}
		notices, got := recordedNotices()
		store := newFleetState(t)
		watch := newHostWatch(store, reach, notices)

		watch.round(t.Context())
		if len(*got) != 0 {
			t.Fatalf("host offline notices at startup = %d, want 0 (already down at the first round): %+v", len(*got), *got)
		}
		manual := hostProbe{reachable: true}
		if _, err := store.UpdateHost("alpha", manual.apply); err != nil {
			t.Fatal(err)
		}
		watch.round(t.Context())

		if len(*got) != 1 {
			t.Fatalf("host offline notices after a drop that follows a manual up check = %d, want 1: %+v", len(*got), *got)
		}
		requireFleetNotices(t, *got)
		if (*got)[0].Code != contracts.CodeHostOffline {
			t.Fatalf("notice code = %v, want CodeHostOffline", (*got)[0].Code)
		}
	})
}

func TestHostOfflineIsAnnouncedOnTheRoundAfterAFailedSave(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		answers := []bool{true, false, false}
		var round int
		reach := func(context.Context, state.Host) bool {
			answer := answers[round]
			round++
			return answer
		}
		path := filepath.Join(t.TempDir(), "state.json")
		notices, got := recordedNotices()
		watch := newHostWatch(newFleetStateAt(t, path), reach, notices)

		watch.round(t.Context())
		unwritableStateDir(t, path)
		watch.round(t.Context())
		if len(*got) != 0 {
			t.Fatalf("host offline notices on a round whose save failed = %d, want 0: %+v", len(*got), *got)
		}
		if err := os.Chmod(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		watch.round(t.Context())

		if len(*got) != 1 {
			t.Fatalf("host offline notices after the save recovered = %d, want 1: %+v", len(*got), *got)
		}
		requireFleetNotices(t, *got)
		if (*got)[0].Code != contracts.CodeHostOffline {
			t.Fatalf("notice code = %v, want CodeHostOffline", (*got)[0].Code)
		}
	})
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

func TestQuotaLowThresholdIsNinetyPercent(t *testing.T) {
	notices, got := recordedNotices()
	watch := newQuotaWatch(nil, notices)
	reset := time.Date(2026, time.December, 18, 12, 0, 0, 0, time.UTC)
	below := usage.AccountLimits{
		Vendor:  "vendora",
		Account: "main",
		Status:  usage.LimitsReady,
		Limits:  []contracts.Limit{{Window: contracts.LimitFiveHour, UsedPercent: 89, ResetsAt: reset}},
	}
	atThreshold := usage.AccountLimits{
		Vendor:  "vendora",
		Account: "main",
		Status:  usage.LimitsReady,
		Limits:  []contracts.Limit{{Window: contracts.LimitFiveHour, UsedPercent: 90, ResetsAt: reset}},
	}

	watch.observe([]usage.AccountLimits{below})
	if len(*got) != 0 {
		t.Fatalf("quota notices at 89 percent = %d, want 0", len(*got))
	}

	watch.observe([]usage.AccountLimits{atThreshold})
	if len(*got) != 1 {
		t.Fatalf("quota notices at 90 percent = %d, want 1: %+v", len(*got), *got)
	}
	if (*got)[0].Code != contracts.CodeQuotaLow {
		t.Fatalf("notice code = %v, want CodeQuotaLow", (*got)[0].Code)
	}
}

func TestQuotaLowIgnoresReadingsThatAreNotReady(t *testing.T) {
	notices, got := recordedNotices()
	watch := newQuotaWatch(nil, notices)
	stale := usage.AccountLimits{
		Vendor: "vendora",
		Status: usage.LimitsStatus(0),
		Limits: []contracts.Limit{{Window: contracts.LimitFiveHour, UsedPercent: 99}},
	}

	watch.observe([]usage.AccountLimits{stale})

	if len(*got) != 0 {
		t.Fatalf("quota notices for a reading that is not ready = %d, want 0", len(*got))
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

func TestSkillPendingAnnouncesASkillCreatedBeforeTheFirstInterval(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		notices, got := recordedNotices()
		mem := &skillsInMemory{nodes: []contracts.Node{{Key: "skill/existing", Kind: contracts.KindSkill, Meta: map[string]string{contracts.MetaState: contracts.StateActive}}}}
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() {
			defer close(done)
			newSkillWatch(nil, notices).watch(ctx, mem)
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

func TestChecksRedIsAnnouncedOnceAndOnlyWhenTheNudgeIsDelivered(t *testing.T) {
	h := newCIHarness(t)
	notices, got := recordedNotices()
	h.loop.notices = notices
	h.failingWithJob()

	h.seeds.accept = false
	h.observe(h.pull("1", contracts.ChecksFailed))
	if len(*got) != 0 {
		t.Fatalf("checks red notices for an undelivered nudge = %d, want 0", len(*got))
	}

	h.seeds.accept = true
	h.observe(h.pull("1", contracts.ChecksFailed))
	h.observe(h.pull("1", contracts.ChecksFailed))

	if len(*got) != 1 {
		t.Fatalf("checks red notices = %d, want 1 for the head: %+v", len(*got), *got)
	}
	requireFleetNotices(t, *got)
	if (*got)[0].Code != contracts.CodeSessionChecksRed {
		t.Fatalf("notice code = %v, want CodeSessionChecksRed", (*got)[0].Code)
	}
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
