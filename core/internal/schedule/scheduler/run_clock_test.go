package scheduler

import (
	"context"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/schedule"
)

type cadenceStore struct {
	fakeScheduleStore

	mu sync.Mutex
}

func (c *cadenceStore) SnapshotSchedules() []schedule.Schedule {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.fakeScheduleStore.SnapshotSchedules()
}

func (c *cadenceStore) StampScheduleRun(name, stampedAt string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for idx := range c.rows {
		if c.rows[idx].Name == name {
			c.rows[idx].LastRun = stampedAt
		}
	}
	return c.fakeScheduleStore.StampScheduleRun(name, stampedAt)
}

func TestRunFiresOnceWhenItsClockPassesTheWindow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &cadenceStore{fakeScheduleStore: fakeScheduleStore{rows: []schedule.Schedule{{
			Name: "digest", Session: "live", Cron: "0 9 * * *", Task: "write the digest",
			LastRun: mustStamp(t, "2026-08-24 09:00"),
		}}}}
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
		if handed := sessions.delivered(); len(handed) != 0 {
			t.Fatalf("handed = %v, want nothing before the window", handed)
		}
		time.Sleep(10 * time.Minute)
		synctest.Wait()
		if handed := sessions.delivered(); len(handed) != 1 {
			t.Fatalf("handed = %v, want the window served once", handed)
		}
	})
}
