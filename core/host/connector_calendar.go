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
	from, to, zone, ok := calendarWindow(input)
	if !ok {
		return nil
	}
	var lines []string
	for _, sched := range v.store.SnapshotSchedules() {
		if sched.Paused {
			continue
		}
		at, err := schedule.NextWindow(sched)
		for ; err == nil && at.Before(from); at, err = schedule.Next(sched, at) {
		}
		for ; err == nil && at.Before(to) && len(lines) < scheduledRunsLimit; at, err = schedule.Next(sched, at) {
			lines = append(lines, v.text(ctx, clitext.HostConnectorScheduledRun, clitext.Params{clitext.ParamName: sched.Name, clitext.ParamTime: at.In(zone).Format(time.RFC3339)}))
		}
	}
	return lines
}

func calendarWindow(input contracts.Input) (time.Time, time.Time, *time.Location, bool) {
	from, err := time.Parse(time.RFC3339, input.Get(paramCalendarFrom))
	if err != nil {
		return time.Time{}, time.Time{}, nil, false
	}
	to, err := time.Parse(time.RFC3339, input.Get(paramCalendarTo))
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
	return from, to, zone, true
}
