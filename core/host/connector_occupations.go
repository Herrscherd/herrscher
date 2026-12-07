package host

import (
	"slices"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/schedule"
)

const (
	occupationLimit     = 200
	maxOccupationWindow = 31 * 24 * time.Hour
)

func (v *connectorVerbs) withOccupations(spec contracts.OperationSpec, request connectors.Request) connectors.Request {
	if spec.Occupations == nil || v.store == nil {
		return request
	}
	from, err := time.Parse(time.RFC3339, request.Values[spec.Occupations.From])
	if err != nil {
		return request
	}
	until, err := time.Parse(time.RFC3339, request.Values[spec.Occupations.To])
	if err != nil || until.Before(from) || until.Sub(from) > maxOccupationWindow {
		return request
	}
	request.Occupations, request.OccupationsCapped = v.occupationsIn(from, until)
	return request
}

func (v *connectorVerbs) occupationsIn(from, until time.Time) ([]contracts.Occupation, bool) {
	var occupations []contracts.Occupation
	capped := false
	schedules := v.store.SnapshotSchedules()
	for index := range schedules {
		if schedules[index].Paused {
			continue
		}
		runs, more := scheduleRuns(schedules[index], from, until, occupationLimit+1-len(occupations))
		occupations = append(occupations, runs...)
		capped = capped || more
		if len(occupations) > occupationLimit {
			break
		}
	}
	slices.SortStableFunc(occupations, func(a, b contracts.Occupation) int { return a.Start.Compare(b.Start) })
	if len(occupations) > occupationLimit {
		return occupations[:occupationLimit], true
	}
	return occupations, capped
}

func scheduleRuns(sched schedule.Schedule, from, until time.Time, room int) ([]contracts.Occupation, bool) {
	run, err := schedule.FirstFrom(sched, from)
	var occupations []contracts.Occupation
	for ; err == nil && run.Before(until); run, err = schedule.Next(sched, run) {
		if len(occupations) == room {
			return occupations, true
		}
		occupations = append(occupations, contracts.Occupation{Start: run, Title: sched.Name, Origin: contracts.OccupationOriginSchedule})
	}
	return occupations, false
}
