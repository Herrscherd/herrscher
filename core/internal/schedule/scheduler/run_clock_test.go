package scheduler

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/schedule"
)

func TestRunFiresOnceWhenItsClockPassesTheWindow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &fakeScheduleStore{rows: []schedule.Schedule{{
			Name: "digest", Session: "live", Cron: "0 9 * * *", Task: "write the digest",
			LastRun: mustStamp(t, "2026-08-24 09:00"),
		}}}
		sessions := &fakeSessions{live: []string{"live"}}
		started := time.Now()
		morning := mkHostTime(t, "2026-08-25 08:55")
		sch := newTestScheduler(store, sessions, morning)
		sch.needs.Now = func() time.Time { return morning.Add(time.Since(started)) }
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		go sch.Run(ctx)

		time.Sleep(4*time.Minute + time.Second)
		synctest.Wait()
		if len(sessions.handed) != 0 {
			t.Fatalf("handed = %v, want nothing before the window", sessions.handed)
		}
		time.Sleep(10 * time.Minute)
		synctest.Wait()
		if len(sessions.handed) != 1 {
			t.Fatalf("handed = %v, want the window served once", sessions.handed)
		}
	})
}
