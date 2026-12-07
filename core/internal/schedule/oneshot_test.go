package schedule

import (
	"testing"
	"time"
)

func oneShotFixture(t *testing.T, at string) Schedule {
	t.Helper()
	instant := mkUTC(t, at)
	return Schedule{
		Name:      "prepare-x",
		Session:   "s1",
		Task:      "prepare",
		At:        instant.Format(time.RFC3339),
		CreatedAt: instant.Add(-2 * time.Hour).Format(time.RFC3339),
	}
}

func TestOneShotRefusesAnInstantAlreadyPast(t *testing.T) {
	sched := oneShotFixture(t, "2027-03-01 08:00")
	if err := Validate(sched, mkUTC(t, "2027-03-01 08:00")); err == nil {
		t.Fatal("Validate accepted an --at that is no longer ahead")
	}
}

func TestOneShotAcceptsAFutureInstant(t *testing.T) {
	sched := oneShotFixture(t, "2027-03-01 08:00")
	if err := Validate(sched, mkUTC(t, "2027-03-01 07:00")); err != nil {
		t.Fatalf("Validate(future --at) = %v, want nil", err)
	}
}

func TestOneShotRefusesAnotherCadenceAlongsideIt(t *testing.T) {
	sched := oneShotFixture(t, "2027-03-01 08:00")
	sched.Every = "24h"
	if err := Validate(sched, mkUTC(t, "2027-03-01 07:00")); err == nil {
		t.Fatal("Validate accepted --at together with --every")
	}
}

func TestOneShotFiresOnceAtItsInstant(t *testing.T) {
	sched := oneShotFixture(t, "2027-03-01 08:00")
	if Due(sched, mkUTC(t, "2027-03-01 07:59")) {
		t.Fatal("Due before the instant")
	}
	if !Due(sched, mkUTC(t, "2027-03-01 08:00")) {
		t.Fatal("not Due at the instant")
	}
}

func TestOneShotIsSpentOnceItsRunIsRecorded(t *testing.T) {
	sched := oneShotFixture(t, "2027-03-01 08:00")
	sched.LastRun = mkUTC(t, "2027-03-01 08:00").Format(time.RFC3339)
	if Due(sched, mkUTC(t, "2027-03-01 09:00")) {
		t.Fatal("a recorded one-shot is still Due")
	}
	if _, err := Next(sched, mkUTC(t, "2027-03-01 09:00")); err == nil {
		t.Fatal("Next returned a window for a spent one-shot")
	}
}

func TestOneShotCatchesUpWithinItsGrace(t *testing.T) {
	sched := oneShotFixture(t, "2027-03-01 08:00")
	fire, late := CatchUp(sched, mkUTC(t, "2027-03-01 08:10"))
	if !fire || late != 10*time.Minute {
		t.Fatalf("CatchUp = %v, %v, want true, 10m", fire, late)
	}
}

func TestOneShotIsStaleBeyondItsGrace(t *testing.T) {
	sched := oneShotFixture(t, "2027-03-01 08:00")
	now := mkUTC(t, "2027-03-01 08:00").Add(DefaultGrace + time.Minute)
	if !Stale(sched, now) {
		t.Fatal("a one-shot past its grace is not Stale")
	}
}

func TestFirstFromReturnsAOneShotNotBeforeFrom(t *testing.T) {
	sched := oneShotFixture(t, "2027-03-01 08:00")
	got, err := FirstFrom(sched, mkUTC(t, "2027-03-01 07:00"))
	if err != nil || !got.Equal(mkUTC(t, "2027-03-01 08:00")) {
		t.Fatalf("FirstFrom = %v, %v, want the instant", got, err)
	}
}

func TestFirstFromHasNoOneShotAfterItsInstant(t *testing.T) {
	sched := oneShotFixture(t, "2027-03-01 08:00")
	if _, err := FirstFrom(sched, mkUTC(t, "2027-03-01 08:01")); err == nil {
		t.Fatal("FirstFrom returned a window for an instant already past")
	}
}
