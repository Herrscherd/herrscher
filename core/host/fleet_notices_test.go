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

type probeChange int

const (
	probeUnchanged probeChange = iota
	probeRemovesHost
	probeReplacesHost
)

type offlineStep struct {
	add, remove bool
	checked     *bool
	overlap     *bool
	reach       bool
	saveFails   bool
	during      probeChange
}

func reading(reachable bool) *bool { return &reachable }

func TestHostOfflineAnnouncesADropOnlyForAHostSeenUp(t *testing.T) {
	cases := []struct {
		name  string
		steps []offlineStep
		want  int
	}{
		{"up then down is announced", []offlineStep{{add: true, reach: true}, {reach: false}}, 1},
		{"up, down, down is announced once", []offlineStep{{add: true, reach: true}, {reach: false}, {reach: false}}, 1},
		{"up, down, up, down is announced twice", []offlineStep{{add: true, reach: true}, {reach: false}, {reach: true}, {reach: false}}, 2},
		{"down at start then down is silent", []offlineStep{{add: true}, {add: false}}, 0},
		{"down at start, manual check up, then down is announced", []offlineStep{{add: true}, {checked: reading(true)}}, 1},
		{"up, manual check down, then down is announced once", []offlineStep{{add: true, reach: true}, {checked: reading(false)}}, 1},
		{"up, down with failed save, then down with saved state is silent", []offlineStep{{add: true, reach: true}, {saveFails: true}, {}}, 1},
		{"up, down with failed save, then up is announced once", []offlineStep{{add: true, reach: true}, {saveFails: true}, {reach: true}}, 1},
		{"down at start with failed save, then down is silent", []offlineStep{{add: true, saveFails: true}, {}}, 0},
		{"host added midway and down is silent", []offlineStep{{}, {add: true}}, 0},
		{"up at start, down before the first tick is announced", []offlineStep{{add: true, reach: true}, {}}, 1},
		{"down with failed save over several rounds is announced once", []offlineStep{{add: true, reach: true}, {saveFails: true}, {saveFails: true}, {saveFails: true}}, 1},
		{"removed host forgets it was up", []offlineStep{{add: true, reach: true}, {remove: true}, {add: true}}, 0},
		{"up saved before start, down at the first round is announced", []offlineStep{{add: true, checked: reading(true)}}, 1},
		{"up, manual check started before a round and saved after it is not counted", []offlineStep{{add: true, reach: true}, {overlap: reading(true)}, {}}, 1},
		{"up, host removed and added back, then down unseen is silent", []offlineStep{{add: true, reach: true}, {remove: true, add: true}}, 0},
		{"up, host removed during its probe is silent", []offlineStep{{add: true, reach: true}, {during: probeRemovesHost}}, 0},
		{"up, host replaced during its probe is silent", []offlineStep{{add: true, reach: true}, {during: probeReplacesHost}}, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				got := runHostOfflineSteps(t, tc.steps)
				if len(got) != tc.want {
					t.Fatalf("host offline notices = %d, want %d: %+v", len(got), tc.want, got)
				}
				requireFleetNotices(t, got)
				for _, notice := range got {
					if notice.Code != contracts.CodeHostOffline {
						t.Fatalf("notice code = %v, want CodeHostOffline", notice.Code)
					}
				}
			})
		})
	}
}

type offlineHarness struct {
	t       *testing.T
	dir     string
	store   *state.State
	watch   *hostWatch
	notices *sessionNotices
	got     *[]recordedNotice
	answer  atomic.Bool
	pending struct {
		mu     sync.Mutex
		change probeChange
	}
}

func runHostOfflineSteps(t *testing.T, steps []offlineStep) []recordedNotice {
	t.Helper()
	h := newOfflineHarness(t)
	h.play(steps)
	return *h.got
}

func newOfflineHarness(t *testing.T) *offlineHarness {
	t.Helper()
	dir := t.TempDir()
	t.Cleanup(func() { setStateDirWritable(t, dir, true) })
	store, err := state.LoadState(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	notices, got := recordedNotices()
	h := &offlineHarness{t: t, dir: dir, store: store, notices: notices, got: got}
	h.watch = newHostWatch(store, h.reach, notices)
	return h
}

func (h *offlineHarness) play(steps []offlineStep) {
	before := h.perform(steps[0])
	ctx, cancel := context.WithCancel(h.t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.watch.run(ctx)
	}()
	synctest.Wait()
	h.settle(steps[0], before)
	for _, step := range steps[1:] {
		started := time.Now()
		time.Sleep(hostWatchEvery / 2)
		before := h.perform(step)
		time.Sleep(hostWatchEvery / 2)
		synctest.Wait()
		h.settle(step, before)
		h.finishOverlap(step, started)
	}
	cancel()
	<-done
}

func (h *offlineHarness) perform(step offlineStep) time.Time {
	h.applyChanges(step)
	h.answer.Store(step.reach)
	h.armProbeChange(step.during)
	return h.reachableAt()
}

func (h *offlineHarness) applyChanges(step offlineStep) {
	setStateDirWritable(h.t, h.dir, true)
	if step.remove {
		h.removeHost()
	}
	if step.add {
		h.addHost()
	}
	if step.checked != nil {
		h.recordManualCheck(*step.checked, time.Now())
	}
	if step.saveFails {
		setStateDirWritable(h.t, h.dir, false)
		requireSavesRefused(h.t, h.dir)
	}
}

func (h *offlineHarness) settle(step offlineStep, before time.Time) {
	if step.saveFails && !h.reachableAt().Equal(before) {
		h.t.Fatal("the reachability save landed although the state dir refuses writes")
	}
}

func (h *offlineHarness) finishOverlap(step offlineStep, started time.Time) {
	if step.overlap == nil {
		return
	}
	time.Sleep(time.Minute)
	h.recordManualCheck(*step.overlap, started)
}

func (h *offlineHarness) reach(context.Context, state.Host) bool {
	h.runProbeChange()
	return h.answer.Load()
}

func (h *offlineHarness) armProbeChange(change probeChange) {
	h.pending.mu.Lock()
	defer h.pending.mu.Unlock()
	h.pending.change = change
}

func (h *offlineHarness) runProbeChange() {
	h.pending.mu.Lock()
	change := h.pending.change
	h.pending.change = probeUnchanged
	h.pending.mu.Unlock()
	var err error
	switch change {
	case probeUnchanged:
	case probeRemovesHost:
		_, err = h.store.RemoveHost("alpha")
	case probeReplacesHost:
		_, err = h.store.RemoveHost("alpha")
		if err == nil {
			now := time.Now()
			err = h.store.AddHost(state.Host{Name: "alpha", Reachable: reading(true), ReachableAt: &now})
		}
	}
	if err != nil {
		h.t.Error(err)
	}
}

func (h *offlineHarness) addHost() {
	if err := h.store.AddHost(state.Host{Name: "alpha"}); err != nil {
		h.t.Fatal(err)
	}
}

func (h *offlineHarness) removeHost() {
	if _, err := h.store.RemoveHost("alpha"); err != nil {
		h.t.Fatal(err)
	}
}

func (h *offlineHarness) recordManualCheck(reachable bool, measuredAt time.Time) {
	probe := hostProbe{reachable: reachable, measuredAt: measuredAt}
	if _, err := h.store.UpdateHost("alpha", probe.apply); err != nil {
		h.t.Fatal(err)
	}
}

func (h *offlineHarness) reachableAt() time.Time {
	host, _ := h.store.FindHost("alpha")
	if host.ReachableAt == nil {
		return time.Time{}
	}
	return *host.ReachableAt
}

func setStateDirWritable(t *testing.T, dir string, writable bool) {
	t.Helper()
	mode := os.FileMode(0o500)
	if writable {
		mode = 0o700
	}
	if err := os.Chmod(dir, mode); err != nil {
		t.Fatal(err)
	}
}

func requireSavesRefused(t *testing.T, dir string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "probe"), nil, 0o600); err == nil {
		t.Fatal("the state dir still accepts writes, so the failed save is not simulated")
	}
}

func TestHostWatchForgetsAHostOnceItIsRemoved(t *testing.T) {
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	notices, _ := recordedNotices()
	watch := newHostWatch(store, func(context.Context, state.Host) bool { return true }, notices)
	for _, name := range []string{"alpha", "beta"} {
		if err := store.AddHost(state.Host{Name: name}); err != nil {
			t.Fatal(err)
		}
	}
	watch.round(t.Context())
	if got := len(watch.hosts); got != 2 {
		t.Fatalf("remembered hosts after a round = %d, want 2", got)
	}
	if _, err := store.RemoveHost("alpha"); err != nil {
		t.Fatal(err)
	}
	watch.round(t.Context())
	if _, kept := watch.hosts["alpha"]; kept {
		t.Fatal("the watch still remembers alpha after it was removed")
	}
	if got := len(watch.hosts); got != 1 {
		t.Fatalf("remembered hosts after a removal = %d, want 1", got)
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
