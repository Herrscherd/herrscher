package host

import (
	"context"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/schedule"
)

const (
	calendarFamily     = "calendar"
	calendarEvents     = "events"
	paramCalendarFrom  = "from"
	paramCalendarTo    = "to"
	paramCalendarZone  = "zone"
	scheduledRunsLimit = 100
)

func (v *connectorVerbs) withScheduledRuns(ctx context.Context, spec contracts.OperationSpec, input contracts.Input, result contracts.Result) contracts.Result {
	if v.family != calendarFamily || spec.Name != calendarEvents || input.JSON {
		return result
	}
	text, ok := result.Data().(string)
	if !ok {
		return result
	}
	runs := v.scheduledRunLines(ctx, input)
	if len(runs) == 0 {
		return result
	}
	return contracts.DataResult(strings.Join(append([]string{text}, runs...), "\n"))
}

func (v *connectorVerbs) scheduledRunLines(ctx context.Context, input contracts.Input) []string {
	if v.store == nil {
		return nil
	}
	from, until, zone, ok := calendarWindow(input)
	if !ok {
		return nil
	}
	var lines []string
	schedules := v.store.SnapshotSchedules()
	for index := range schedules {
		if schedules[index].Paused {
			continue
		}
		lines = append(lines, v.scheduleRuns(ctx, schedules[index], from, until, zone, scheduledRunsLimit-len(lines))...)
	}
	return lines
}

func (v *connectorVerbs) scheduleRuns(ctx context.Context, sched schedule.Schedule, from, until time.Time, zone *time.Location, limit int) []string {
	run, err := schedule.NextWindow(sched)
	for ; err == nil && run.Before(from); run, err = schedule.Next(sched, run) {
	}
	var lines []string
	for ; err == nil && run.Before(until) && len(lines) < limit; run, err = schedule.Next(sched, run) {
		lines = append(lines, v.text(ctx, clitext.HostConnectorScheduledRun, clitext.Params{clitext.ParamName: sched.Name, clitext.ParamTime: run.In(zone).Format(time.RFC3339)}))
	}
	return lines
}

func calendarWindow(input contracts.Input) (time.Time, time.Time, *time.Location, bool) {
	from, err := time.Parse(time.RFC3339, input.Get(paramCalendarFrom))
	if err != nil {
		return time.Time{}, time.Time{}, nil, false
	}
	until, err := time.Parse(time.RFC3339, input.Get(paramCalendarTo))
	if err != nil {
		return time.Time{}, time.Time{}, nil, false
	}
	zone := time.UTC
	if name := strings.TrimSpace(input.Get(paramCalendarZone)); name != "" {
		loaded, err := time.LoadLocation(name)
		if err != nil {
			return time.Time{}, time.Time{}, nil, false
		}
		zone = loaded
	}
	return from, until, zone, true
}
