package skillcmd

import (
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/dayfiles"
	"github.com/Herrscherd/herrscher/core/internal/skillopening"
)

const deployKey = "agents/alpha/skills/deploy"

func sessionsOf(t *testing.T, rows []row, key string) int {
	t.Helper()
	found := rowNamed(t, rows, key)
	if found.Sessions == nil {
		t.Fatalf("row %q carries no sessions field: %+v", key, found)
	}
	return *found.Sessions
}

func TestALearnedSkillCountsTheDistinctSessionsThatOpenedIt(t *testing.T) {
	b := newBench(t)
	b.memory = holding(learned(deployKey, "", nil), learned("agents/alpha/skills/idle", "", nil))
	b.openedAt(deployKey, time.Hour, "alpha", "s1", "")
	b.openedAt(deployKey, 2*time.Hour, "alpha", "s1", "")
	b.openedAt(deployKey, 3*time.Hour, "alpha", "s2", "")
	rows := b.rows(t, local)
	if got := sessionsOf(t, rows, deployKey); got != 2 {
		t.Fatalf("sessions of deploy = %d, want 2 distinct sessions", got)
	}
	if got := sessionsOf(t, rows, "agents/alpha/skills/idle"); got != 0 {
		t.Fatalf("sessions of an unopened skill = %d, want 0", got)
	}
}

func TestAnOpeningOutsideRetentionIsNotCounted(t *testing.T) {
	b := newBench(t)
	b.memory = holding(learned(deployKey, "", nil))
	b.openedAt(deployKey, skillopening.Retention+dayfiles.Day, "alpha", "s1", "")
	if got := sessionsOf(t, b.rows(t, local), deployKey); got != 0 {
		t.Fatalf("sessions = %d, want 0 for an opening past retention", got)
	}
}

func TestTheSessionsFieldIsOmittedWhenADayFileIsUnreadable(t *testing.T) {
	b := newBench(t)
	b.memory = holding(learned(deployKey, "", nil))
	b.openedAt(deployKey, time.Hour, "alpha", "s1", "")
	b.unreadableDays = []string{"2026-12-20.jsonl"}
	rows := b.rows(t, local)
	if found := rowNamed(t, rows, deployKey); found.Sessions != nil {
		t.Fatalf("sessions = %d with an unreadable day file, want the field omitted", *found.Sessions)
	}
}

func TestTheSessionsFieldIsOnlyOnLearnedRows(t *testing.T) {
	b := newBench(t)
	b.install(t, "ship", described("ship", "Installed"))
	b.memory = holding(learned(deployKey, "", nil))
	rows := b.rows(t, local)
	if found := rowNamed(t, rows, "ship"); found.Sessions != nil {
		t.Fatalf("an installed skill carries sessions = %d", *found.Sessions)
	}
}
