//go:build !windows

package host

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/schedule"
)

func freeArgs(until, minutes string) []string {
	return []string{"calendar", "free", "work", "--from", "2027-03-01T00:00:00Z", "--to", until, "--zone", "UTC", "--minutes", minutes, "--json"}
}

func freeSlotsOf(t *testing.T, rig driveRig, until, minutes string) []freeSlot {
	t.Helper()
	out, err := rig.dispatch(t, freeArgs(until, minutes)...)
	if err != nil {
		t.Fatalf("calendar free: %v", err)
	}
	var slots []freeSlot
	if err := json.Unmarshal([]byte(out), &slots); err != nil {
		t.Fatalf("calendar free --json = %q: %v", out, err)
	}
	return slots
}

func assertFreeSlots(t *testing.T, got, want []freeSlot) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("calendar free = %+v, want %+v", got, want)
	}
	for idx := range want {
		if !got[idx].Start.Equal(want[idx].Start) || !got[idx].End.Equal(want[idx].End) || got[idx].Minutes != want[idx].Minutes {
			t.Fatalf("calendar free = %+v, want %+v", got, want)
		}
	}
}

func dailyNightlyRun(t *testing.T, rig driveRig) {
	t.Helper()
	if err := rig.store.PutSchedule(schedule.Schedule{Name: "nightly", Task: "revue", Every: "24h", CreatedAt: "2027-02-28T09:00:00Z"}); err != nil {
		t.Fatal(err)
	}
}

func TestFreeSubtractsTheInstantsOfScheduledRuns(t *testing.T) {
	rig, store := newCalendarRig(t)
	store.declareFree(pluginFreeSlot{Start: utc(0, 0), End: utc(7, 30)}, pluginFreeSlot{Start: utc(8, 30), End: utc(12, 0)})
	dailyNightlyRun(t, rig)
	got := freeSlotsOf(t, rig, "2027-03-01T12:00:00Z", "30")
	assertFreeSlots(t, got, []freeSlot{
		{Start: utc(0, 0), End: utc(7, 30), Minutes: 450},
		{Start: utc(8, 30), End: utc(9, 0), Minutes: 30},
		{Start: utc(9, 1), End: utc(12, 0), Minutes: 179},
	})
}

func TestFreeDropsSlotsShorterThanTheMinutesAsked(t *testing.T) {
	rig, store := newCalendarRig(t)
	store.declareFree(pluginFreeSlot{Start: utc(0, 0), End: utc(7, 30)}, pluginFreeSlot{Start: utc(8, 30), End: utc(12, 0)})
	dailyNightlyRun(t, rig)
	got := freeSlotsOf(t, rig, "2027-03-01T12:00:00Z", "60")
	assertFreeSlots(t, got, []freeSlot{
		{Start: utc(0, 0), End: utc(7, 30), Minutes: 450},
		{Start: utc(9, 1), End: utc(12, 0), Minutes: 179},
	})
}

func TestFreeRefusesMinutesOutsideTheRange(t *testing.T) {
	rig, _ := newCalendarRig(t)
	for _, minutes := range []string{"0", "1441", "soon"} {
		_, err := rig.dispatch(t, freeArgs("2027-03-01T12:00:00Z", minutes)...)
		if err == nil || !strings.Contains(err.Error(), errConnectorMinutesInvalid.Error()) {
			t.Fatalf("calendar free --minutes %s: %v, want the minutes refusal", minutes, err)
		}
	}
}

func TestFreeIsNeverAWriteToTheRemote(t *testing.T) {
	rig, store := newCalendarRig(t)
	store.declareFree(pluginFreeSlot{Start: utc(0, 0), End: utc(7, 30)}, pluginFreeSlot{Start: utc(8, 30), End: utc(12, 0)})
	dailyNightlyRun(t, rig)
	freeSlotsOf(t, rig, "2027-03-01T12:00:00Z", "30")
	if created, invites := store.snapshot(); len(created) != 0 || invites != 0 {
		t.Fatalf("calendar free wrote to the remote: created %v, invites %d", created, invites)
	}
}

func TestFreeRefusesAWindowWhoseRunsCannotAllBeCounted(t *testing.T) {
	rig, _ := newCalendarRig(t)
	if err := rig.store.PutSchedule(schedule.Schedule{Name: "minutely", Task: "revue", Every: "1m", CreatedAt: "2027-02-28T09:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	_, err := rig.dispatch(t, freeArgs("2027-03-02T00:00:00Z", "30")...)
	if err == nil || !strings.Contains(err.Error(), errConnectorScheduleCapped.Error()) {
		t.Fatalf("calendar free over a window of many runs: %v, want the capped refusal", err)
	}
}
