package host

import (
	"context"
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/schedule"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func oneShotRow(t *testing.T, name, at string) schedule.Schedule {
	t.Helper()
	return schedule.Schedule{
		Name: name, Session: "live", Task: "prepare", At: mustStamp(t, at),
		CreatedAt: mustStamp(t, "2026-08-25 08:00"),
	}
}

func TestTickRetiresAOneShotOnceItRuns(t *testing.T) {
	store := &fakeScheduleStore{rows: []schedule.Schedule{oneShotRow(t, "prepare-e1", "2026-08-25 09:00")}}
	sessions := &fakeScheduleSessions{rows: []state.Session{{Name: "live"}}}
	var seeded []string
	sch := newTestScheduler(store, sessions, &fakeScheduleCreator{}, &seeded, mkHostTime(t, "2026-08-25 09:00"))
	sch.tick(context.Background())
	sch.wait()
	if len(seeded) != 1 {
		t.Fatalf("seeded = %v, want the one-shot delivered once", seeded)
	}
	if len(store.removed) != 1 || store.removed[0] != "prepare-e1" {
		t.Fatalf("removed = %v, want the one-shot retired after its run", store.removed)
	}
	if len(store.stamped) != 0 {
		t.Fatalf("stamped = %v, a one-shot has no cadence to restart", store.stamped)
	}
}

func TestTickRetiresAOneShotThatMissedItsGrace(t *testing.T) {
	store := &fakeScheduleStore{rows: []schedule.Schedule{oneShotRow(t, "prepare-e1", "2026-08-25 09:00")}}
	sessions := &fakeScheduleSessions{rows: []state.Session{{Name: "live"}}}
	var seeded []string
	sch := newTestScheduler(store, sessions, &fakeScheduleCreator{}, &seeded, mkHostTime(t, "2026-08-25 12:00"))
	sch.tick(context.Background())
	sch.wait()
	if len(seeded) != 0 {
		t.Fatalf("seeded = %v, want a preparation three hours late left out", seeded)
	}
	if len(store.removed) != 1 {
		t.Fatalf("removed = %v, want the stale one-shot retired", store.removed)
	}
}

func TestCatchUpFiresAOneShotMissedWithinItsGrace(t *testing.T) {
	store := &fakeScheduleStore{rows: []schedule.Schedule{oneShotRow(t, "prepare-e1", "2026-08-25 09:00")}}
	sessions := &fakeScheduleSessions{rows: []state.Session{{Name: "live"}}}
	var seeded []string
	sch := newTestScheduler(store, sessions, &fakeScheduleCreator{}, &seeded, mkHostTime(t, "2026-08-25 09:20"))
	sch.catchUp(context.Background())
	sch.wait()
	if len(seeded) != 1 {
		t.Fatalf("seeded = %v, want the one-shot caught up within its grace", seeded)
	}
	if len(store.removed) != 1 {
		t.Fatalf("removed = %v, want the caught-up one-shot retired", store.removed)
	}
}

func TestOneShotWhoseRemovalFailsIsNeverDelivered(t *testing.T) {
	store := &fakeScheduleStore{rows: []schedule.Schedule{oneShotRow(t, "prepare-e1", "2026-08-25 09:00")}, removeErr: errors.New("disk refused the removal")}
	sessions := &fakeScheduleSessions{rows: []state.Session{{Name: "live"}}}
	var seeded []string
	sch := newTestScheduler(store, sessions, &fakeScheduleCreator{}, &seeded, mkHostTime(t, "2026-08-25 09:00"))
	for range 3 {
		sch.tick(context.Background())
		sch.wait()
	}
	if len(seeded) != 0 {
		t.Fatalf("seeded = %v, want a one-shot whose retirement failed never delivered", seeded)
	}
}

func TestOneShotIsDeliveredAtMostOnceAcrossTicks(t *testing.T) {
	store := &fakeScheduleStore{rows: []schedule.Schedule{oneShotRow(t, "prepare-e1", "2026-08-25 09:00")}}
	sessions := &fakeScheduleSessions{rows: []state.Session{{Name: "live"}}}
	var seeded []string
	sch := newTestScheduler(store, sessions, &fakeScheduleCreator{}, &seeded, mkHostTime(t, "2026-08-25 09:00"))
	for range 3 {
		sch.tick(context.Background())
		sch.wait()
	}
	if len(seeded) != 1 {
		t.Fatalf("seeded = %v, want the one-shot delivered exactly once", seeded)
	}
}
