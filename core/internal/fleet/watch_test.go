package fleet_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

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

func TestWatchAnnouncesADropOnlyForAHostSeenUp(t *testing.T) {
	cases := []struct {
		name  string
		steps []offlineStep
		want  int
	}{
		{"up then down is announced", []offlineStep{{add: true, reach: true}, {reach: false}}, 1},
		{"up, down, down is announced once", []offlineStep{{add: true, reach: true}, {reach: false}, {reach: false}}, 1},
		{"up, down, up, down is announced twice", []offlineStep{{add: true, reach: true}, {reach: false}, {reach: true}, {reach: false}}, 2},
		{"down at start then down is silent", []offlineStep{{add: true}, {add: false}}, 0},
		{"down at start, manual check up, then down is announced", []offlineStep{{add: true}, {checked: new(true)}}, 1},
		{"up, manual check down, then down is announced once", []offlineStep{{add: true, reach: true}, {checked: new(false)}}, 1},
		{"up, down with failed save, then down with saved state is silent", []offlineStep{{add: true, reach: true}, {saveFails: true}, {}}, 1},
		{"up, down with failed save, then up is announced once", []offlineStep{{add: true, reach: true}, {saveFails: true}, {reach: true}}, 1},
		{"down at start with failed save, then down is silent", []offlineStep{{add: true, saveFails: true}, {}}, 0},
		{"host added midway and down is silent", []offlineStep{{}, {add: true}}, 0},
		{"up at start, down before the first tick is announced", []offlineStep{{add: true, reach: true}, {}}, 1},
		{"down with failed save over several rounds is announced once", []offlineStep{{add: true, reach: true}, {saveFails: true}, {saveFails: true}, {saveFails: true}}, 1},
		{"removed host forgets it was up", []offlineStep{{add: true, reach: true}, {remove: true}, {add: true}}, 0},
		{"up saved before start, down at the first round is announced", []offlineStep{{add: true, checked: new(true)}}, 1},
		{"up, manual check started before a round and saved after it is not counted", []offlineStep{{add: true, reach: true}, {overlap: new(true)}, {}}, 1},
		{"up, host removed and added back, then down unseen is silent", []offlineStep{{add: true, reach: true}, {remove: true, add: true}}, 0},
		{"up, host removed during its probe is silent", []offlineStep{{add: true, reach: true}, {during: probeRemovesHost}}, 0},
		{"up, host replaced during its probe is silent", []offlineStep{{add: true, reach: true}, {during: probeReplacesHost}}, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				got := runHostOfflineSteps(t, tc.steps)
				if want := slices.Repeat([]string{"alpha"}, tc.want); !slices.Equal(got, want) {
					t.Fatalf("hosts announced offline = %q, want %q", got, want)
				}
			})
		})
	}
}

type offlineHarness struct {
	t       *testing.T
	dir     string
	store   *state.State
	watch   *fleet.Watch
	offline []string
	answer  atomic.Bool
	pending struct {
		mu     sync.Mutex
		change probeChange
	}
}

func runHostOfflineSteps(t *testing.T, steps []offlineStep) []string {
	t.Helper()
	h := newOfflineHarness(t)
	h.play(steps)
	return h.offline
}

func newOfflineHarness(t *testing.T) *offlineHarness {
	t.Helper()
	dir := t.TempDir()
	t.Cleanup(func() { setStateDirWritable(t, dir, true) })
	store, err := state.LoadState(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	h := &offlineHarness{t: t, dir: dir, store: store}
	h.watch = fleet.NewWatch(store, h.reach, func(name string) { h.offline = append(h.offline, name) })
	return h
}

func (h *offlineHarness) play(steps []offlineStep) {
	before := h.perform(steps[0])
	ctx, cancel := context.WithCancel(h.t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.watch.Run(ctx)
	}()
	synctest.Wait()
	h.settle(steps[0], before)
	for _, step := range steps[1:] {
		started := time.Now()
		time.Sleep(fleet.WatchEvery / 2)
		before := h.perform(step)
		time.Sleep(fleet.WatchEvery / 2)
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

func (h *offlineHarness) reach(context.Context, fleet.Host) bool {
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
			err = h.store.AddHost(fleet.Host{Name: "alpha", Reachable: new(true), ReachableAt: &now})
		}
	}
	if err != nil {
		h.t.Error(err)
	}
}

func (h *offlineHarness) addHost() {
	if err := h.store.AddHost(fleet.Host{Name: "alpha"}); err != nil {
		h.t.Fatal(err)
	}
}

func (h *offlineHarness) removeHost() {
	if _, err := h.store.RemoveHost("alpha"); err != nil {
		h.t.Fatal(err)
	}
}

func (h *offlineHarness) recordManualCheck(reachable bool, measuredAt time.Time) {
	record := func(host *fleet.Host) error {
		host.Reachable, host.ReachableAt = &reachable, &measuredAt
		return nil
	}
	if _, err := h.store.UpdateHost("alpha", record); err != nil {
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

func TestWatchForgetsAHostOnceItIsRemoved(t *testing.T) {
	store := newStore(t, fleet.Host{Name: "alpha"}, fleet.Host{Name: "beta"})
	watch := fleet.NewWatch(store, func(context.Context, fleet.Host) bool { return true }, func(string) {})
	watch.Round(t.Context())
	if got := watch.Remembered(); !slices.Equal(got, []string{"alpha", "beta"}) {
		t.Fatalf("remembered = %q, want both hosts", got)
	}
	if _, err := store.RemoveHost("alpha"); err != nil {
		t.Fatal(err)
	}
	watch.Round(t.Context())
	if got := watch.Remembered(); !slices.Equal(got, []string{"beta"}) {
		t.Fatalf("remembered = %q, want alpha forgotten", got)
	}
}
