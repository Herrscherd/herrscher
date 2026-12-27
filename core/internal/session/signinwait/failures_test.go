package signinwait_test

import (
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/session/signinwait"
)

func TestTheOldestFailureIsTheFirstByNameWhenTwoFailedTogether(t *testing.T) {
	failedAt := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	var failures signinwait.Failures
	failures.Fail("zeta", failedAt)
	failures.Fail("alpha", failedAt)
	failures.Fail("older", failedAt.Add(-time.Hour))

	if oldest, found := failures.Oldest([]string{"zeta", "quiet", "alpha"}); !found || oldest != "alpha" {
		t.Fatalf("oldest = %q, %t, want alpha among the sessions asked about", oldest, found)
	}
}

func TestAFailureIsForgottenOnceTheSessionWorks(t *testing.T) {
	var failures signinwait.Failures
	failures.Fail("main", time.Now())
	failures.Clear("main")
	if oldest, found := failures.Oldest([]string{"main"}); found {
		t.Fatalf("oldest = %q after the session worked again, want none", oldest)
	}
}

func TestNilFailuresRememberNothing(t *testing.T) {
	var failures *signinwait.Failures
	failures.Clear("main")
	failures.Fail("main", time.Now())
	if oldest, found := failures.Oldest([]string{"main"}); found {
		t.Fatalf("oldest = %q without a memory, want none", oldest)
	}
}
