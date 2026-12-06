package host

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/schedule"
)

const (
	calendarFamily     = "calendar"
	calendarEvents     = "events"
	paramCalendarPath  = "calendar"
	paramCalendarFrom  = "from"
	paramCalendarTo    = "to"
	paramCalendarZone  = "zone"
	originCalendar     = "calendar"
	originSchedule     = "schedule"
	scheduledRunsLimit = 100
)

var (
	errConnectorSlotTaken     = errors.New("the slot is already taken in its calendar")
	errConnectorSlotUnchecked = errors.New("the slot cannot be checked: give a from and a to in RFC 3339")
)

type agendaEvent struct {
	Calendar string     `json:"calendar,omitempty"`
	ID       string     `json:"id,omitempty"`
	Title    string     `json:"title"`
	Start    time.Time  `json:"start"`
	End      *time.Time `json:"end,omitempty"`
	AllDay   bool       `json:"all_day,omitempty"`
	Origin   string     `json:"origin"`
}

type calendarEventRecord struct {
	Calendar string    `json:"calendar"`
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	Start    time.Time `json:"start"`
	End      time.Time `json:"end"`
	AllDay   bool      `json:"all_day"`
}

func (r calendarEventRecord) agenda() agendaEvent {
	event := agendaEvent{Calendar: r.Calendar, ID: r.ID, Title: r.Title, Start: r.Start, AllDay: r.AllDay, Origin: originCalendar}
	if !r.End.IsZero() {
		end := r.End
		event.End = &end
	}
	return event
}

type calendarSpan struct {
	from  time.Time
	until time.Time
	zone  *time.Location
}

func (s calendarSpan) overlaps(event agendaEvent) bool {
	end := event.Start
	if event.End != nil {
		end = *event.End
	}
	return event.Start.Before(s.until) && end.After(s.from)
}

func calendarWindow(values map[string]string) (calendarSpan, bool) {
	from, err := time.Parse(time.RFC3339, values[paramCalendarFrom])
	if err != nil {
		return calendarSpan{}, false
	}
	until, err := time.Parse(time.RFC3339, values[paramCalendarTo])
	if err != nil {
		return calendarSpan{}, false
	}
	zone, ok := calendarZone(values[paramCalendarZone])
	if !ok {
		return calendarSpan{}, false
	}
	return calendarSpan{from: from, until: until, zone: zone}, true
}

func calendarZone(name string) (*time.Location, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return time.UTC, true
	}
	zone, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC, false
	}
	return zone, true
}

func windowValues(values map[string]string) map[string]string {
	return map[string]string{
		paramCalendarFrom: values[paramCalendarFrom],
		paramCalendarTo:   values[paramCalendarTo],
		paramCalendarZone: values[paramCalendarZone],
	}
}

func (v *connectorVerbs) agendaOf(ctx context.Context, spec contracts.OperationSpec, input contracts.Input) (contracts.Result, error) {
	request, err := v.request(spec, input)
	if err != nil {
		return contracts.Result{}, err
	}
	events, err := v.readAgenda(ctx, v.caller(ctx), request.Target, windowValues(request.Values))
	if err != nil {
		return contracts.Result{}, err
	}
	events = append(events, v.scheduleAgenda(request.Values)...)
	slices.SortStableFunc(events, func(a, b agendaEvent) int { return a.Start.Compare(b.Start) })
	if input.JSON {
		return connectorJSON(events)
	}
	zone, _ := calendarZone(request.Values[paramCalendarZone])
	return contracts.DataResult(v.agendaText(ctx, events, zone)), nil
}

func (v *connectorVerbs) readAgenda(ctx context.Context, caller connectors.Caller, target string, values map[string]string) ([]agendaEvent, error) {
	result, err := v.service.Run(ctx, caller, connectors.Request{Operation: calendarEvents, Target: target, Paths: make(map[string]string), Values: values, Local: make(map[string]string)})
	if err != nil {
		return nil, v.runFailure(ctx, caller, target, err)
	}
	events := make([]agendaEvent, 0)
	if len(result.Data) == 0 {
		return events, nil
	}
	var records []calendarEventRecord
	if err := json.Unmarshal(result.Data, &records); err != nil {
		return nil, err
	}
	for index := range records {
		events = append(events, records[index].agenda())
	}
	return events, nil
}

func (v *connectorVerbs) scheduleAgenda(values map[string]string) []agendaEvent {
	window, ok := calendarWindow(values)
	if v.store == nil || !ok {
		return nil
	}
	var events []agendaEvent
	schedules := v.store.SnapshotSchedules()
	for index := range schedules {
		if schedules[index].Paused {
			continue
		}
		events = append(events, scheduleRuns(schedules[index], window, scheduledRunsLimit-len(events))...)
	}
	return events
}

func scheduleRuns(sched schedule.Schedule, window calendarSpan, limit int) []agendaEvent {
	run, err := schedule.NextWindow(sched)
	for ; err == nil && run.Before(window.from); run, err = schedule.Next(sched, run) {
	}
	var events []agendaEvent
	for ; err == nil && run.Before(window.until) && len(events) < limit; run, err = schedule.Next(sched, run) {
		events = append(events, agendaEvent{Title: sched.Name, Start: run, Origin: originSchedule})
	}
	return events
}

func (v *connectorVerbs) checkSlot(ctx context.Context, caller connectors.Caller, request connectors.Request) error {
	if v.family != calendarFamily {
		return nil
	}
	window, ok := calendarWindow(request.Values)
	if !ok {
		return errConnectorSlotUnchecked
	}
	events, err := v.readAgenda(ctx, caller, request.Target, windowValues(request.Values))
	if err != nil {
		return err
	}
	calendar := request.Paths[paramCalendarPath]
	if slices.ContainsFunc(events, func(event agendaEvent) bool { return event.Calendar == calendar && window.overlaps(event) }) {
		return errConnectorSlotTaken
	}
	return nil
}

func (v *connectorVerbs) agendaText(ctx context.Context, events []agendaEvent, zone *time.Location) string {
	if len(events) == 0 {
		return v.text(ctx, clitext.HostConnectorAgendaEmpty, nil)
	}
	lines := make([]string, 0, len(events))
	for _, event := range events {
		lines = append(lines, v.agendaLine(ctx, event, zone))
	}
	return strings.Join(lines, "\n")
}

func (v *connectorVerbs) agendaLine(ctx context.Context, event agendaEvent, zone *time.Location) string {
	params := clitext.Params{
		clitext.ParamStart:  event.Start.In(zone).Format(time.RFC3339),
		clitext.ParamTitle:  event.Title,
		clitext.ParamOrigin: v.originText(ctx, event.Origin),
	}
	if event.End == nil {
		return v.text(ctx, clitext.HostConnectorAgendaPoint, params)
	}
	params[clitext.ParamEnd] = event.End.In(zone).Format(time.RFC3339)
	return v.text(ctx, clitext.HostConnectorAgendaSpan, params)
}

func (v *connectorVerbs) originText(ctx context.Context, origin string) string {
	if origin == originSchedule {
		return v.text(ctx, clitext.HostConnectorOriginSchedule, nil)
	}
	return v.text(ctx, clitext.HostConnectorOriginCalendar, nil)
}
