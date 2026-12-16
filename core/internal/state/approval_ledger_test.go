package state

import (
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestRecordApprovalCountsTheGrantsOfTheDay(t *testing.T) {
	st := NewState(filepath.Join(t.TempDir(), "state.json"))
	day := time.Date(2026, 12, 15, 9, 0, 0, 0, time.Local)
	for range 3 {
		if err := st.RecordApproval(day); err != nil {
			t.Fatal(err)
		}
	}
	if got := st.ApprovalsOn(day.Add(5 * time.Hour)); got != 3 {
		t.Fatalf("ApprovalsOn = %d, want 3 grants on the same day", got)
	}
}

func TestRecordApprovalStartsAfresh(t *testing.T) {
	st := NewState(filepath.Join(t.TempDir(), "state.json"))
	day := time.Date(2026, 12, 15, 9, 0, 0, 0, time.Local)
	if err := st.RecordApproval(day); err != nil {
		t.Fatal(err)
	}
	nextDay := day.AddDate(0, 0, 1)
	if got := st.ApprovalsOn(nextDay); got != 0 {
		t.Fatalf("ApprovalsOn the next day = %d, want 0", got)
	}
	if err := st.RecordApproval(nextDay); err != nil {
		t.Fatal(err)
	}
	if got := st.ApprovalsOn(nextDay); got != 1 {
		t.Fatalf("ApprovalsOn = %d, want 1 after one grant on the new day", got)
	}
}

func TestRecordApprovalSurvivesAReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	day := time.Date(2026, 12, 15, 9, 0, 0, 0, time.Local)
	st := NewState(path)
	if err := st.RecordApproval(day); err != nil {
		t.Fatal(err)
	}
	reloaded, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := reloaded.ApprovalsOn(day); got != 1 {
		t.Fatalf("reloaded ApprovalsOn = %d, want the grant to be persisted", got)
	}
}

func TestRecordApprovalCountsTheRealDayWhenTheClockGoesBack(t *testing.T) {
	st := NewState(filepath.Join(t.TempDir(), "state.json"))
	sixteenth := time.Date(2026, 12, 16, 9, 0, 0, 0, time.Local)
	fifteenth := sixteenth.AddDate(0, 0, -1)
	for range 3 {
		if err := st.RecordApproval(sixteenth); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := st.RecordApproval(fifteenth); err != nil {
			t.Fatal(err)
		}
	}
	if got := st.ApprovalsOn(fifteenth); got != 2 {
		t.Fatalf("ApprovalsOn(15/12) = %d, want the 2 grants of the real day", got)
	}
}

func TestRecordApprovalCountsEveryConcurrentGrant(t *testing.T) {
	st := NewState(filepath.Join(t.TempDir(), "state.json"))
	now := time.Date(2026, 12, 15, 9, 0, 0, 0, time.Local)
	const grants = 32
	var wg sync.WaitGroup
	for range grants {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := st.RecordApproval(now); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if got := st.ApprovalsOn(now); got != grants {
		t.Fatalf("ApprovalsOn = %d, want %d concurrent grants counted", got, grants)
	}
}
