package schedule

import "time"

// Run is one coming run of a schedule.
type Run struct {
	Schedule string
	At       time.Time
}

// Runs returns the runs of the schedules that are not paused from from, included, to until, excluded, in time order and then in the order of schedules. It stops at limit and reports whether more remained.
func Runs(schedules []Schedule, from, until time.Time, limit int) ([]Run, bool) {
	cursors := make([]runCursor, 0, len(schedules))
	for index := range schedules {
		if schedules[index].Paused {
			continue
		}
		if run, err := FirstFrom(schedules[index], from); err == nil && run.Before(until) {
			cursors = append(cursors, runCursor{sched: schedules[index], index: index, next: run})
		}
	}
	for root := len(cursors) - 1; root >= 0; root-- {
		siftDown(cursors, root)
	}
	var runs []Run
	for len(cursors) > 0 && len(runs) < limit {
		current := cursors[0]
		runs = append(runs, Run{Schedule: current.sched.Name, At: current.next})
		if run, err := Next(current.sched, current.next); err == nil && run.Before(until) {
			cursors[0].next = run
		} else {
			last := len(cursors) - 1
			cursors[0] = cursors[last]
			cursors = cursors[:last]
		}
		siftDown(cursors, 0)
	}
	return runs, len(cursors) > 0
}

type runCursor struct {
	sched Schedule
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
		left := root + root + 1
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
