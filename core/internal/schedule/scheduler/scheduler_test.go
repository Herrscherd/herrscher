package scheduler

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/schedule"
)

type fakeScheduleStore struct {
	rows      []schedule.Schedule
	stamped   []string
	stampedAt []string
	refuse    error
}

func (f *fakeScheduleStore) RequireScheduleCreator(schedule.Schedule) error { return f.refuse }

func TestAScheduleWhoseCreatorLostTheRoleDoesNotFire(t *testing.T) {
	store := &fakeScheduleStore{
		rows:   []schedule.Schedule{{Name: "digest", Session: "live", Every: "30m", Task: "t", CreatedBy: "sam", LastRun: mustStamp(t, "2026-08-25 09:00")}},
		refuse: errors.New("the creator no longer writes the project"),
	}
	sessions := &fakeSessions{live: []string{"live"}}
	sch := newTestScheduler(store, sessions, mkHostTime(t, "2026-08-25 09:05"))
	if err := sch.Fire(t.Context(), "digest"); err == nil {
		t.Fatal("Fire fired a schedule whose creator lost the role")
	}
	if len(sessions.handed) != 0 {
		t.Fatalf("handed = %v, want nothing handed to a session", sessions.handed)
	}
}

func (f *fakeScheduleStore) SnapshotSchedules() []schedule.Schedule {
	return append([]schedule.Schedule(nil), f.rows...)
}

func (f *fakeScheduleStore) StampScheduleRun(name, at string) error {
	f.stamped = append(f.stamped, name)
	f.stampedAt = append(f.stampedAt, at)
	return nil
}

type fakeSessions struct {
	live   []string
	opened []string
	refuse error
	handed []string

	mu sync.Mutex
}

func (f *fakeSessions) Live(name string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Contains(f.live, name)
}

func (f *fakeSessions) delivered() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.handed)
}

func (f *fakeSessions) Open(_ context.Context, name string, _ schedule.Schedule) error {
	if f.refuse != nil {
		return f.refuse
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.opened = append(f.opened, name)
	f.live = append(f.live, name)
	return nil
}

func (f *fakeSessions) Hand(session, task string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.handed = append(f.handed, session+"|"+task)
	return true
}

func mkHostTime(t *testing.T, s string) time.Time {
	t.Helper()
	got, err := time.ParseInLocation("2006-01-02 15:04", s, time.Local)
	if err != nil {
		t.Fatalf("bad fixture %q: %v", s, err)
	}
	return got
}

func mustStamp(t *testing.T, s string) string {
	t.Helper()
	return mkHostTime(t, s).UTC().Format(time.RFC3339)
}

func newTestScheduler(store Store, sessions *fakeSessions, now time.Time) *Scheduler {
	return New(Needs{Store: store, Sessions: sessions, Now: func() time.Time { return now }, Tick: time.Minute, Log: slog.New(slog.DiscardHandler)})
}

func TestTickSeedsTheNamedSession(t *testing.T) {
	store := &fakeScheduleStore{rows: []schedule.Schedule{{
		Name: "digest", Session: "live", Every: "30m", Task: "read the PRs",
		LastRun: mustStamp(t, "2026-08-25 09:00"),
	}}}
	sessions := &fakeSessions{live: []string{"live"}}
	sch := newTestScheduler(store, sessions, mkHostTime(t, "2026-08-25 09:30"))
	sch.tick(t.Context())
	sch.wait()
	if len(sessions.handed) != 1 || sessions.handed[0] != "live|read the PRs" {
		t.Fatalf("handed = %v, want one seed into live", sessions.handed)
	}
	if len(store.stamped) != 1 {
		t.Fatalf("stamped = %v, want LastRun advanced once", store.stamped)
	}
}

func TestTickLeavesAScheduleAloneBeforeItsWindow(t *testing.T) {
	store := &fakeScheduleStore{rows: []schedule.Schedule{{
		Name: "digest", Session: "live", Every: "30m", Task: "t",
		LastRun: mustStamp(t, "2026-08-25 09:00"),
	}}}
	sessions := &fakeSessions{live: []string{"live"}}
	sch := newTestScheduler(store, sessions, mkHostTime(t, "2026-08-25 09:10"))
	sch.tick(t.Context())
	sch.wait()
	if len(sessions.handed) != 0 {
		t.Fatalf("handed = %v, want nothing before the window", sessions.handed)
	}
}

func TestTickDoesNotStackASecondTurnOnTheSameSchedule(t *testing.T) {
	store := &fakeScheduleStore{rows: []schedule.Schedule{{
		Name: "digest", Session: "live", Every: "1m", Task: "t",
		LastRun: mustStamp(t, "2026-08-25 09:00"),
	}}}
	sessions := &fakeSessions{live: []string{"live"}}
	sch := newTestScheduler(store, sessions, mkHostTime(t, "2026-08-25 09:30"))
	if !sch.claim("digest") {
		t.Fatal("claim refused on a free schedule")
	}
	sch.tick(t.Context())
	sch.wait()
	if len(sessions.handed) != 0 {
		t.Fatalf("handed = %v, want nothing while the previous turn is in flight", sessions.handed)
	}
	sch.release("digest")
	sch.tick(t.Context())
	sch.wait()
	if len(sessions.handed) != 1 {
		t.Fatalf("handed = %v, want the next tick to fire once the token is free", sessions.handed)
	}
}

func TestAnAbsentSessionTargetCreatesNothing(t *testing.T) {
	store := &fakeScheduleStore{rows: []schedule.Schedule{{
		Name: "digest", Session: "gone", Every: "30m", Task: "t",
		LastRun: mustStamp(t, "2026-08-25 09:00"),
	}}}
	sessions := &fakeSessions{}
	sch := newTestScheduler(store, sessions, mkHostTime(t, "2026-08-25 09:30"))
	sch.tick(t.Context())
	sch.wait()
	if len(sessions.opened) != 0 {
		t.Errorf("opened = %v, want nothing: the operator named a session", sessions.opened)
	}
	if len(sessions.handed) != 0 {
		t.Errorf("handed = %v, want nothing", sessions.handed)
	}
	if len(store.stamped) != 0 {
		t.Errorf("stamped = %v, want LastRun left alone", store.stamped)
	}
}

func TestAnAgentTargetCreatesItsSessionOnceThenReusesIt(t *testing.T) {
	store := &fakeScheduleStore{rows: []schedule.Schedule{{
		Name: "digest", Agent: "scout", Every: "30m", Task: "t",
		LastRun: mustStamp(t, "2026-08-25 09:00"),
	}}}
	sessions := &fakeSessions{}
	sch := newTestScheduler(store, sessions, mkHostTime(t, "2026-08-25 09:30"))

	sch.tick(t.Context())
	sch.wait()
	sch.tick(t.Context())
	sch.wait()

	if len(sessions.opened) != 1 || sessions.opened[0] != "schedule-digest" {
		t.Fatalf("opened = %v, want exactly one schedule-digest", sessions.opened)
	}
	if len(sessions.handed) != 2 {
		t.Fatalf("handed = %v, want both ticks delivered", sessions.handed)
	}
}

func TestASessionThatWillNotOpenLeavesTheWindowUnstamped(t *testing.T) {
	store := &fakeScheduleStore{rows: []schedule.Schedule{{
		Name: "digest", Agent: "scout", Every: "30m", Task: "t",
		LastRun: mustStamp(t, "2026-08-25 09:00"),
	}}}
	sessions := &fakeSessions{refuse: errors.New("no worktree today")}
	sch := newTestScheduler(store, sessions, mkHostTime(t, "2026-08-25 09:30"))
	sch.tick(t.Context())
	sch.wait()
	if len(sessions.handed) != 0 || len(store.stamped) != 0 {
		t.Fatalf("handed = %v, stamped = %v, want the window retried, not recorded", sessions.handed, store.stamped)
	}
}

func TestAPausedScheduleNeverFires(t *testing.T) {
	store := &fakeScheduleStore{rows: []schedule.Schedule{{
		Name: "digest", Session: "live", Every: "30m", Task: "t", Paused: true,
		LastRun: mustStamp(t, "2026-08-25 09:00"),
	}}}
	sessions := &fakeSessions{live: []string{"live"}}
	sch := newTestScheduler(store, sessions, mkHostTime(t, "2026-08-25 23:00"))
	sch.tick(t.Context())
	sch.catchUp(t.Context())
	sch.wait()
	if len(sessions.handed) != 0 {
		t.Fatalf("handed = %v, want nothing from a paused schedule", sessions.handed)
	}
}

func TestCatchUpAnnouncesThatTheTurnIsLate(t *testing.T) {
	store := &fakeScheduleStore{rows: []schedule.Schedule{{
		Name: "digest", Session: "live", Cron: "0 9 * * *", Task: "read the PRs",
		LastRun: mustStamp(t, "2026-08-24 09:00"),
	}}}
	sessions := &fakeSessions{live: []string{"live"}}
	sch := newTestScheduler(store, sessions, mkHostTime(t, "2026-08-25 09:45"))
	sch.catchUp(t.Context())
	sch.wait()
	if len(sessions.handed) != 1 {
		t.Fatalf("handed = %v, want one late fire", sessions.handed)
	}
	if !strings.Contains(sessions.handed[0], "45m") || !strings.HasSuffix(sessions.handed[0], "read the PRs") {
		t.Fatalf("handed = %q, want the task behind a lateness note", sessions.handed[0])
	}
}

func TestCatchUpSaysNothingWhenTheTurnIsOnTime(t *testing.T) {
	store := &fakeScheduleStore{rows: []schedule.Schedule{{
		Name: "digest", Session: "live", Cron: "0 9 * * *", Task: "read the PRs",
		LastRun: mustStamp(t, "2026-08-24 09:00"),
	}}}
	sessions := &fakeSessions{live: []string{"live"}}
	sch := newTestScheduler(store, sessions, mkHostTime(t, "2026-08-25 09:00"))
	sch.catchUp(t.Context())
	sch.wait()
	if len(sessions.handed) != 1 || sessions.handed[0] != "live|read the PRs" {
		t.Fatalf("handed = %v, want the bare task with no lateness note", sessions.handed)
	}
}

func TestFireNowIgnoresTheCadenceAndLeavesLastRunAlone(t *testing.T) {
	store := &fakeScheduleStore{rows: []schedule.Schedule{{
		Name: "digest", Session: "live", Cron: "0 9 * * *", Task: "t",
		LastRun: mustStamp(t, "2026-08-25 09:00"),
	}}}
	sessions := &fakeSessions{live: []string{"live"}}
	sch := newTestScheduler(store, sessions, mkHostTime(t, "2026-08-25 09:05"))
	if err := sch.Fire(t.Context(), "digest"); err != nil {
		t.Fatalf("Fire: %v", err)
	}
	sch.wait()
	if len(sessions.handed) != 1 {
		t.Fatalf("handed = %v, want one out-of-band fire", sessions.handed)
	}
	if len(store.stamped) != 0 {
		t.Fatalf("stamped = %v, want an out-of-band fire not to move the cadence", store.stamped)
	}
	err := sch.Fire(t.Context(), "nope")
	if missing, ok := errors.AsType[*schedule.NotFoundError](err); !ok || missing.Name != "nope" {
		t.Errorf("Fire(unknown): err = %v, want a schedule.NotFoundError naming nope", err)
	}
}

func TestFireNowRunsAPausedSchedule(t *testing.T) {
	store := &fakeScheduleStore{rows: []schedule.Schedule{{
		Name: "digest", Session: "live", Every: "30m", Task: "t", Paused: true,
		LastRun: mustStamp(t, "2026-08-25 09:00"),
	}}}
	sessions := &fakeSessions{live: []string{"live"}}
	sch := newTestScheduler(store, sessions, mkHostTime(t, "2026-08-25 09:05"))
	if err := sch.Fire(t.Context(), "digest"); err != nil {
		t.Fatalf("Fire: %v", err)
	}
	sch.wait()
	if len(sessions.handed) != 1 {
		t.Fatalf("handed = %v, want the paused schedule fired by hand", sessions.handed)
	}
}

func TestTickForgetsAWindowOlderThanItsGrace(t *testing.T) {
	store := &fakeScheduleStore{rows: []schedule.Schedule{{
		Name: "digest", Session: "live", Cron: "0 9 * * *", Task: "t",
		LastRun: mustStamp(t, "2026-08-24 09:00"),
	}}}
	sessions := &fakeSessions{live: []string{"live"}}
	sch := newTestScheduler(store, sessions, mkHostTime(t, "2026-08-25 18:00"))
	sch.tick(t.Context())
	sch.wait()
	if len(sessions.handed) != 0 {
		t.Fatalf("handed = %v, want a nine-o'clock window not served at six in the evening", sessions.handed)
	}
	if len(store.stamped) != 1 {
		t.Fatalf("stamped = %v, want the cadence restarted from now", store.stamped)
	}
}

func TestTickLeavesAScheduleInFlightAlone(t *testing.T) {
	store := &fakeScheduleStore{rows: []schedule.Schedule{{
		Name: "digest", Session: "live", Cron: "0 9 * * *", Task: "t",
		LastRun: mustStamp(t, "2026-08-24 09:00"),
	}}}
	sessions := &fakeSessions{live: []string{"live"}}
	sch := newTestScheduler(store, sessions, mkHostTime(t, "2026-08-25 18:00"))
	if !sch.claim("digest") {
		t.Fatal("claim refused on a free schedule")
	}
	sch.tick(t.Context())
	sch.wait()
	if len(store.stamped) != 0 {
		t.Fatalf("stamped = %v, want nothing touched while a turn is in flight", store.stamped)
	}
}

func TestFireNowSaysWhenNoSessionTookTheTask(t *testing.T) {
	store := &fakeScheduleStore{rows: []schedule.Schedule{{
		Name: "digest", Session: "gone", Every: "30m", Task: "t",
		LastRun: mustStamp(t, "2026-08-25 09:00"),
	}}}
	sessions := &fakeSessions{}
	sch := newTestScheduler(store, sessions, mkHostTime(t, "2026-08-25 09:05"))
	err := sch.Fire(t.Context(), "digest")
	if missed, ok := errors.AsType[*NotTakenError](err); !ok || missed.Name != "digest" {
		t.Fatalf("Fire over an absent session: err = %v, want a NotTakenError naming digest", err)
	}
}

func TestRunWaitsForTheFirstTickBeforeCatchingUp(t *testing.T) {
	store := &fakeScheduleStore{rows: []schedule.Schedule{{
		Name: "digest", Session: "live", Cron: "0 9 * * *", Task: "t",
		LastRun: mustStamp(t, "2026-08-24 09:00"),
	}}}
	sessions := &fakeSessions{live: []string{"live"}}
	sch := newTestScheduler(store, sessions, mkHostTime(t, "2026-08-25 09:45"))
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { sch.Run(ctx); close(done) }()
	cancel()
	<-done
	sch.wait()
	if len(sessions.handed) != 0 {
		t.Fatalf("handed = %v, want nothing before the first tick", sessions.handed)
	}
}

func TestTickStampsTheWindowAndNotTheMomentItWasNoticed(t *testing.T) {
	store := &fakeScheduleStore{rows: []schedule.Schedule{{
		Name: "digest", Session: "live", Every: "30m", Task: "t",
		LastRun: mustStamp(t, "2026-08-25 09:00"),
	}}}
	sessions := &fakeSessions{live: []string{"live"}}
	noticed := mkHostTime(t, "2026-08-25 09:30").Add(40 * time.Second)
	sch := newTestScheduler(store, sessions, noticed)
	sch.tick(t.Context())
	sch.wait()
	if len(store.stampedAt) != 1 {
		t.Fatalf("stampedAt = %v, want one stamp", store.stampedAt)
	}
	if want := mustStamp(t, "2026-08-25 09:30"); store.stampedAt[0] != want {
		t.Fatalf("stampedAt = %q, want %q (the cadence drifted by the delay)", store.stampedAt[0], want)
	}
}

func TestCatchUpStampsTheMissedWindowAndNotTheBoot(t *testing.T) {
	store := &fakeScheduleStore{rows: []schedule.Schedule{{
		Name: "digest", Session: "live", Every: "24h", Task: "t",
		LastRun: mustStamp(t, "2026-08-24 09:00"),
	}}}
	sessions := &fakeSessions{live: []string{"live"}}
	sch := newTestScheduler(store, sessions, mkHostTime(t, "2026-08-25 09:12"))
	sch.catchUp(t.Context())
	sch.wait()
	if len(store.stampedAt) != 1 {
		t.Fatalf("stampedAt = %v, want one stamp", store.stampedAt)
	}
	if want := mustStamp(t, "2026-08-25 09:00"); store.stampedAt[0] != want {
		t.Fatalf("stampedAt = %q, want %q", store.stampedAt[0], want)
	}
}

func TestCatchUpSkipsAScheduleWhoseCadenceNoLongerReads(t *testing.T) {
	store := &fakeScheduleStore{rows: []schedule.Schedule{{
		Name: "broken", Session: "live", Cron: "0 9 * *", Task: "t",
		LastRun: mustStamp(t, "2026-08-24 09:00"),
	}}}
	sessions := &fakeSessions{live: []string{"live"}}
	sch := newTestScheduler(store, sessions, mkHostTime(t, "2026-08-25 09:12"))
	sch.catchUp(t.Context())
	sch.wait()
	if len(sessions.handed) != 0 || len(store.stamped) != 0 {
		t.Fatalf("handed = %v, stamped = %v, want nothing on an unreadable cadence", sessions.handed, store.stamped)
	}
}

func TestRunStopsWithItsContext(t *testing.T) {
	store := &fakeScheduleStore{}
	sessions := &fakeSessions{}
	sch := newTestScheduler(store, sessions, mkHostTime(t, "2026-08-25 09:00"))
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { sch.Run(ctx); close(done) }()
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return when its context was cancelled")
	}
}

type releasingScheduleStore struct {
	fakeScheduleStore

	afterSnapshot func()
}

func (r *releasingScheduleStore) SnapshotSchedules() []schedule.Schedule {
	rows := r.fakeScheduleStore.SnapshotSchedules()
	if hook := r.afterSnapshot; hook != nil {
		r.afterSnapshot = nil
		hook()
	}
	return rows
}

func TestTickDoesNotFireAgainAWindowThatFinishedWhileItSnapshotted(t *testing.T) {
	store := &releasingScheduleStore{fakeScheduleStore: fakeScheduleStore{rows: []schedule.Schedule{{
		Name: "digest", Session: "live", Every: "30m", Task: "t",
		LastRun: mustStamp(t, "2026-08-25 09:00"),
	}}}}
	sessions := &fakeSessions{live: []string{"live"}}
	sch := newTestScheduler(store, sessions, mkHostTime(t, "2026-08-25 09:30"))
	if !sch.claim("digest") {
		t.Fatal("claim refused on a free schedule")
	}
	store.afterSnapshot = func() {
		at := mustStamp(t, "2026-08-25 09:30")
		store.rows[0].LastRun = at
		if err := store.StampScheduleRun("digest", at); err != nil {
			t.Fatal(err)
		}
		sch.release("digest")
	}
	sch.tick(t.Context())
	sch.wait()
	if len(sessions.handed) != 0 {
		t.Fatalf("handed = %v, want no second turn for the 09:30 window that already fired", sessions.handed)
	}
}

func TestFireRefusesAScheduleWhoseTurnIsStillInFlight(t *testing.T) {
	store := &fakeScheduleStore{rows: []schedule.Schedule{{Name: "digest", Session: "live", Every: "30m", Task: "t"}}}
	sessions := &fakeSessions{live: []string{"live"}}
	sch := newTestScheduler(store, sessions, mkHostTime(t, "2026-08-25 09:05"))
	if !sch.claim("digest") {
		t.Fatal("claim refused on a free schedule")
	}
	err := sch.Fire(t.Context(), "digest")
	if busy, ok := errors.AsType[*BusyError](err); !ok || busy.Name != "digest" {
		t.Fatalf("Fire over a turn in flight: err = %v, want a BusyError naming digest", err)
	}
	if len(sessions.handed) != 0 {
		t.Fatalf("handed = %v, want no second turn", sessions.handed)
	}
}
