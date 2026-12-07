package host

import (
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/schedule"
)

const (
	occupationLimit     = 200
	maxOccupationWindow = 31 * 24 * time.Hour
	heapArity           = 2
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
	schedules := v.store.SnapshotSchedules()
	cursors := make([]runCursor, 0, len(schedules))
	for index := range schedules {
		if schedules[index].Paused {
			continue
		}
		if run, err := schedule.FirstFrom(schedules[index], from); err == nil && run.Before(until) {
			cursors = append(cursors, runCursor{sched: schedules[index], index: index, next: run})
		}
	}
	for root := len(cursors)/heapArity - 1; root >= 0; root-- {
		siftDown(cursors, root)
	}
	var occupations []contracts.Occupation
	for len(cursors) > 0 && len(occupations) <= occupationLimit {
		current := cursors[0]
		occupations = append(occupations, contracts.Occupation{Start: current.next, Title: current.sched.Name, Origin: contracts.OccupationOriginSchedule})
		if run, err := schedule.Next(current.sched, current.next); err == nil && run.Before(until) {
			cursors[0].next = run
		} else {
			last := len(cursors) - 1
			cursors[0] = cursors[last]
			cursors = cursors[:last]
		}
		siftDown(cursors, 0)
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

func earlier(left, right *runCursor) bool {
	if !left.next.Equal(right.next) {
		return left.next.Before(right.next)
	}
	return left.index < right.index
}

func siftDown(cursors []runCursor, root int) {
	for {
		least := root
		left := heapArity*root + 1
		if left < len(cursors) && earlier(&cursors[left], &cursors[least]) {
			least = left
		}
		if right := left + 1; right < len(cursors) && earlier(&cursors[right], &cursors[least]) {
			least = right
		}
		if least == root {
			return
		}
		cursors[root], cursors[least] = cursors[least], cursors[root]
		root = least
	}
}
