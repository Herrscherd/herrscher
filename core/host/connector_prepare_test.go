//go:build !windows

package host

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/schedule"
)

func soonEvent(id string, ahead time.Duration) memoryEvent {
	start := time.Now().UTC().Add(ahead).Truncate(time.Minute)
	return memoryEvent{Calendar: "primary", ID: id, Title: "Revue", Start: start, End: start.Add(time.Hour)}
}

func scheduleNamed(t *testing.T, rig driveRig, name string) (schedule.Schedule, bool) {
	t.Helper()
	for _, sched := range rig.store.SnapshotSchedules() {
		if sched.Name == name {
			return sched, true
		}
	}
	return schedule.Schedule{}, false
}

func TestPrepareSchedulesTheMeetingOneLeadBeforeItStarts(t *testing.T) {
	rig, store := newCalendarRig(t)
	event := soonEvent("e9", 3*time.Hour)
	store.occupy(event)
	out, err := operatorDispatch(t, rig, "calendar", "prepare", "work", "--event", "e9", "--session", "s1")
	if err != nil {
		t.Fatalf("calendar prepare: %v", err)
	}
	if !strings.Contains(out, "prepare-e9") {
		t.Fatalf("calendar prepare = %q, want the name of the scheduled preparation", out)
	}
	sched, ok := scheduleNamed(t, rig, "prepare-e9")
	if !ok {
		t.Fatal("calendar prepare stored no schedule named prepare-e9")
	}
	if sched.Session != "s1" || sched.At != event.Start.Add(-defaultPrepareLead).Format(time.RFC3339) {
		t.Fatalf("prepare-e9 = session %q at %q, want session s1 at %s", sched.Session, sched.At, event.Start.Add(-defaultPrepareLead).Format(time.RFC3339))
	}
	if created, invites := store.snapshot(); len(created) != 0 || invites != 0 {
		t.Fatalf("calendar prepare wrote to the remote: created %v, invites %d", created, invites)
	}
}

func TestPrepareHonoursTheLeadAsked(t *testing.T) {
	rig, store := newCalendarRig(t)
	event := soonEvent("e9", 3*time.Hour)
	store.occupy(event)
	if _, err := operatorDispatch(t, rig, "calendar", "prepare", "work", "--event", "e9", "--session", "s1", "--lead", "1h"); err != nil {
		t.Fatalf("calendar prepare --lead 1h: %v", err)
	}
	sched, ok := scheduleNamed(t, rig, "prepare-e9")
	if !ok || sched.At != event.Start.Add(-time.Hour).Format(time.RFC3339) {
		t.Fatalf("prepare-e9 = %+v, want it one hour before the event", sched)
	}
}

func TestPrepareRefusesWhatItCannotSchedule(t *testing.T) {
	cases := []struct {
		name string
		args []string
		seed func(*memoryCalendar)
		want error
	}{
		{name: "blank event", args: []string{"calendar", "prepare", "work", "--event", " ", "--session", "s1"}, want: errConnectorEventMissing},
		{name: "unknown event", args: []string{"calendar", "prepare", "work", "--event", "nope", "--session", "s1"}, want: errConnectorEventNotFound},
		{name: "instant already past", args: []string{"calendar", "prepare", "work", "--event", "e8", "--session", "s1"}, seed: func(c *memoryCalendar) { c.occupy(soonEvent("e8", 10*time.Minute)) }, want: errConnectorPreparePast},
		{name: "invalid lead", args: []string{"calendar", "prepare", "work", "--event", "e9", "--session", "s1", "--lead", "soon"}, seed: func(c *memoryCalendar) { c.occupy(soonEvent("e9", 3*time.Hour)) }, want: errConnectorLeadInvalid},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rig, store := newCalendarRig(t)
			if tc.seed != nil {
				tc.seed(store)
			}
			_, err := operatorDispatch(t, rig, tc.args...)
			if err == nil || !strings.Contains(err.Error(), tc.want.Error()) {
				t.Fatalf("calendar prepare: %v, want %v", err, tc.want)
			}
			if stored := rig.store.SnapshotSchedules(); len(stored) != 0 {
				t.Fatalf("a refused preparation was stored: %+v", stored)
			}
		})
	}
}

func TestPrepareRefusesAnUnknownSession(t *testing.T) {
	rig, store := newCalendarRig(t)
	store.occupy(soonEvent("e9", 3*time.Hour))
	_, err := operatorDispatch(t, rig, "calendar", "prepare", "work", "--event", "e9", "--session", "ghost")
	var missing *NotFoundError
	if !errors.As(err, &missing) {
		t.Fatalf("calendar prepare into an unknown session: %v, want a not found refusal", err)
	}
	if _, ok := scheduleNamed(t, rig, "prepare-e9"); ok {
		t.Fatal("a preparation for an unknown session was stored")
	}
}

func TestPrepareRefusesASecondPreparationOfTheSameEvent(t *testing.T) {
	rig, store := newCalendarRig(t)
	store.occupy(soonEvent("e9", 3*time.Hour))
	if _, err := operatorDispatch(t, rig, "calendar", "prepare", "work", "--event", "e9", "--session", "s1"); err != nil {
		t.Fatalf("first calendar prepare: %v", err)
	}
	_, err := operatorDispatch(t, rig, "calendar", "prepare", "work", "--event", "e9", "--session", "s1")
	var exists *scheduleExistsError
	if !errors.As(err, &exists) {
		t.Fatalf("second calendar prepare: %v, want the schedule already exists refusal", err)
	}
}

func TestPrepareIsRefusedFromASession(t *testing.T) {
	rig, store := newCalendarRig(t)
	store.occupy(soonEvent("e9", 3*time.Hour))
	rig.refusedWithoutAQuestion(t, "calendar", "prepare", "work", "--event", "e9", "--session", "s1")
	if _, ok := scheduleNamed(t, rig, "prepare-e9"); ok {
		t.Fatal("a session scheduled a preparation")
	}
}
