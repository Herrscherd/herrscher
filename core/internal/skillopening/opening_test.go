package skillopening

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/dayfiles"
)

func openingNow() time.Time {
	return time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
}

func storeIn(t *testing.T) Store {
	t.Helper()
	return Store{Dir: filepath.Join(t.TempDir(), "openings"), Now: openingNow}
}

func openingAt(at time.Time, skill, session, turn string) Opening {
	return Opening{Time: at, Skill: skill, Version: 2, Agent: "claude", Session: session, Project: "herrscher", Turn: turn}
}

func TestRecordKeepsEachOpeningAndReadsItBackInThePeriod(t *testing.T) {
	store := storeIn(t)
	old := openingAt(openingNow().AddDate(0, 0, -10), "archive", "s1", "t0")
	recent := openingAt(openingNow().Add(-time.Hour), "deploy", "s1", "t1")
	beforeSince := openingAt(openingNow().AddDate(0, 0, -7).Add(-2*time.Hour), "review", "s1", "t2")
	if err := store.Record(context.Background(), []Opening{old, recent, beforeSince}); err != nil {
		t.Fatalf("Record: %v", err)
	}
	got, unreadable, err := store.Openings(openingNow().AddDate(0, 0, -7), openingNow())
	if err != nil {
		t.Fatalf("Openings: %v", err)
	}
	if len(unreadable) != 0 {
		t.Fatalf("unreadable days %v", unreadable)
	}
	if len(got) != 1 || got[0].Skill != "deploy" || got[0].Turn != "t1" || got[0].Version != 2 {
		t.Fatalf("Openings in the period = %+v, want only the recent deploy", got)
	}
}

func TestRecordWritesATurnOnceForTheSameSessionAndSkill(t *testing.T) {
	store := storeIn(t)
	first := openingAt(openingNow(), "deploy", "s1", "t1")
	if err := store.Record(context.Background(), []Opening{first}); err != nil {
		t.Fatalf("Record: %v", err)
	}
	if err := store.Record(context.Background(), []Opening{first, openingAt(openingNow(), "deploy", "s2", "t1")}); err != nil {
		t.Fatalf("Record again: %v", err)
	}
	got, _, err := store.Openings(openingNow().Add(-time.Hour), openingNow())
	if err != nil {
		t.Fatalf("Openings: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d openings, want 2 (the replayed turn s1/t1 once, plus s2/t1)", len(got))
	}
}

func TestRecordDoesNotDeduplicateOpeningsWithoutATurn(t *testing.T) {
	store := storeIn(t)
	untimed := openingAt(openingNow(), "deploy", "s1", "")
	if err := store.Record(context.Background(), []Opening{untimed, untimed}); err != nil {
		t.Fatalf("Record: %v", err)
	}
	if err := store.Record(context.Background(), []Opening{untimed}); err != nil {
		t.Fatalf("Record again: %v", err)
	}
	got, _, err := store.Openings(openingNow().Add(-time.Hour), openingNow())
	if err != nil {
		t.Fatalf("Openings: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d openings, want 3 when no turn is given", len(got))
	}
}

func TestRecordPrunesDaysPastRetention(t *testing.T) {
	store := storeIn(t)
	ancient := openingAt(openingNow().Add(-Retention-48*time.Hour), "archive", "s1", "t0")
	if err := os.MkdirAll(store.Dir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := store.Record(context.Background(), []Opening{ancient}); err != nil {
		t.Fatalf("Record of an old day: %v", err)
	}
	if err := store.Record(context.Background(), []Opening{openingAt(openingNow(), "deploy", "s1", "t1")}); err != nil {
		t.Fatalf("Record: %v", err)
	}
	entries, err := os.ReadDir(store.Dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("%d day files left, want only today's", len(entries))
	}
}

func TestOpeningsSkipsAMalformedLineAndKeepsTheOthers(t *testing.T) {
	store := storeIn(t)
	if err := store.Record(context.Background(), []Opening{openingAt(openingNow(), "deploy", "s1", "t1")}); err != nil {
		t.Fatalf("Record: %v", err)
	}
	file := filepath.Join(store.Dir, dayfiles.FileName(openingNow()))
	appended, err := os.OpenFile(file, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	if _, writeErr := appended.WriteString("not json\n"); writeErr != nil {
		t.Fatalf("WriteString: %v", writeErr)
	}
	if closeErr := appended.Close(); closeErr != nil {
		t.Fatalf("Close: %v", closeErr)
	}
	got, unreadable, err := store.Openings(openingNow().Add(-time.Hour), openingNow())
	if err != nil || len(unreadable) != 0 {
		t.Fatalf("Openings: unreadable %v, err %v", unreadable, err)
	}
	if len(got) != 1 || got[0].Skill != "deploy" {
		t.Fatalf("Openings = %+v, want the readable deploy opening", got)
	}
}

func TestOpeningsReportsAnOversizedDayAndStillReturnsTheOthers(t *testing.T) {
	store := storeIn(t)
	if err := store.Record(context.Background(), []Opening{openingAt(openingNow(), "deploy", "s1", "t1")}); err != nil {
		t.Fatalf("Record: %v", err)
	}
	yesterday := dayfiles.FileName(openingNow().AddDate(0, 0, -1))
	if err := os.WriteFile(filepath.Join(store.Dir, yesterday), nil, 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.Truncate(filepath.Join(store.Dir, yesterday), dayfiles.MaxFile+1); err != nil {
		t.Fatalf("Truncate: %v", err)
	}
	got, unreadable, err := store.Openings(openingNow().AddDate(0, 0, -1), openingNow())
	if err != nil {
		t.Fatalf("Openings: %v", err)
	}
	if len(unreadable) != 1 || unreadable[0] != yesterday {
		t.Fatalf("unreadable = %v, want the oversized day alone", unreadable)
	}
	if len(got) != 1 || got[0].Skill != "deploy" {
		t.Fatalf("Openings = %+v, want the readable deploy opening", got)
	}
}

func TestOpeningsOfAMissingDirectoryAreEmpty(t *testing.T) {
	store := Store{Dir: filepath.Join(t.TempDir(), "absent"), Now: openingNow}
	got, unreadable, err := store.Openings(openingNow().AddDate(0, 0, -7), openingNow())
	if err != nil || len(got) != 0 || len(unreadable) != 0 {
		t.Fatalf("Openings = %+v, %v, %v; want nothing and no error", got, unreadable, err)
	}
}
