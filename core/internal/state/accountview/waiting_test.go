package accountview_test

import (
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/health"
	"github.com/Herrscherd/herrscher/core/internal/session/signinwait"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/accountview"
)

func failedSince(start time.Time) *signinwait.Failures {
	var failures signinwait.Failures
	failures.Fail("zeta", start)
	failures.Fail("alpha", start.Add(time.Minute))
	for _, name := range []string{"gone", "remote", "other", "home"} {
		failures.Fail(name, start.Add(-time.Hour))
	}
	return &failures
}

func TestTheWaitingSessionIsTheOldestFailedOneOfTheProfile(t *testing.T) {
	failures := failedSince(time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC))
	sessions := []state.Session{
		{Name: "alpha", Vendor: vendor, Account: "work"},
		{Name: "zeta", Vendor: vendor},
		{Name: "gone", Vendor: vendor, Account: "work", Archived: true},
		{Name: "remote", Vendor: vendor, Account: "work", Host: "elsewhere"},
		{Name: "other", Vendor: "otherkind", Account: "work"},
		{Name: "home", Vendor: vendor, Account: "home"},
	}
	cases := []struct {
		name      string
		profile   string
		isDefault bool
		want      *health.WaitingSession
	}{
		{name: "the named profile keeps only its own sessions", profile: "work", want: &health.WaitingSession{Session: "alpha", Account: "work"}},
		{name: "the default profile also takes the sessions that follow it", profile: "work", isDefault: true, want: &health.WaitingSession{Session: "zeta"}},
		{name: "a session on another profile is not waiting here", profile: "other-account"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := accountview.Waiting(failures, sessions, vendor, tc.profile, tc.isDefault)
			switch {
			case tc.want == nil && got != nil:
				t.Fatalf("waiting = %+v, want none", got)
			case tc.want != nil && (got == nil || *got != *tc.want):
				t.Fatalf("waiting = %+v, want %+v", got, tc.want)
			}
		})
	}
}
