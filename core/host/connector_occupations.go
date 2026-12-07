package host

import (
	"container/heap"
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
	cursors := &runCursors{}
	schedules := v.store.SnapshotSchedules()
	for index := range schedules {
		if schedules[index].Paused {
			continue
		}
		if run, err := schedule.FirstFrom(schedules[index], from); err == nil && run.Before(until) {
			*cursors = append(*cursors, runCursor{sched: schedules[index], index: index, next: run})
		}
	}
	heap.Init(cursors)
	var occupations []contracts.Occupation
	for cursors.Len() > 0 && len(occupations) <= occupationLimit {
		current := (*cursors)[0]
		occupations = append(occupations, contracts.Occupation{Start: current.next, Title: current.sched.Name, Origin: contracts.OccupationOriginSchedule})
		if run, err := schedule.Next(current.sched, current.next); err == nil && run.Before(until) {
			(*cursors)[0].next = run
			heap.Fix(cursors, 0)
		} else {
			heap.Pop(cursors)
		}
	}
	if len(occupations) > occupationLimit {
		return occupations[:occupationLimit], true
	}
	return occupations, false
}

type runCursor struct {
	sched schedule.Schedule
	index int
	next  time.Time
}

type runCursors []runCursor

func (c *runCursors) Len() int { return len(*c) }

func (c *runCursors) Less(left, right int) bool {
	if !(*c)[left].next.Equal((*c)[right].next) {
		return (*c)[left].next.Before((*c)[right].next)
	}
	return (*c)[left].index < (*c)[right].index
}

func (c *runCursors) Swap(left, right int) { (*c)[left], (*c)[right] = (*c)[right], (*c)[left] }

func (c *runCursors) Push(item any) {
	if cursor, ok := item.(runCursor); ok {
		*c = append(*c, cursor)
	}
}

func (c *runCursors) Pop() any {
	last := (*c)[len(*c)-1]
	*c = (*c)[:len(*c)-1]
	return last
}
