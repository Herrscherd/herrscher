package host

import (
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/schedule"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type scheduleAgenda struct {
	store *state.State
}

func (a scheduleAgenda) Occupations(from, until time.Time, limit int) ([]contracts.Occupation, bool) {
	runs, capped := schedule.Runs(a.store.SnapshotSchedules(), from, until, limit)
	occupations := make([]contracts.Occupation, 0, len(runs))
	for _, run := range runs {
		occupations = append(occupations, contracts.Occupation{Start: run.At, Title: run.Schedule, Origin: contracts.OccupationOriginSchedule})
	}
	return occupations, capped
}
