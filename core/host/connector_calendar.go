package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/schedule"
)

const (
	paramCalendarPath      = "calendar"
	paramCalendarTitle     = "title"
	paramCalendarFrom      = "from"
	paramCalendarTo        = "to"
	paramCalendarZone      = "zone"
	originCalendar         = "calendar"
	originSchedule         = "schedule"
	calendarSnapshotSource = "snapshot"
	agendaLimit            = 200
	scheduleScanLimit      = 1000
	maxCalendarWindow      = 31 * 24 * time.Hour
)

var (
	errConnectorSlotTaken      = errors.New("the slot is already taken in its calendar")
	errConnectorSlotUnchecked  = errors.New("the slot cannot be checked: give a from and a to in RFC 3339")
	errConnectorWindowReversed = errors.New("the window ends before it starts: to comes after from")
	errConnectorEventsRead     = errors.New("the events of the calendar cannot be read")
	errConnectorWindowTooLong  = errors.New("the window is longer than 31 days: narrow it with from and to")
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

type agendaReport struct {
	Events        []agendaEvent `json:"events"`
	Hidden        int           `json:"hidden"`
	HiddenAtLeast bool          `json:"hidden_at_least,omitempty"`
	SnapshotAt    *time.Time    `json:"snapshot_at,omitempty"`
}

type agendaRead struct {
	events     []agendaEvent
	snapshotAt *time.Time
}

type calendarEventRecord struct {
	Calendar string    `json:"calendar"`
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	Start    time.Time `json:"start"`
	End      time.Time `json:"end"`
	AllDay   bool      `json:"all_day"`
}

type calendarSnapshotMeta struct {
	Source   string    `json:"source"`
	SyncedAt time.Time `json:"synced_at"`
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
}

func (s calendarSpan) overlaps(event agendaEvent) bool {
	end := event.Start
	if event.End != nil {
		end = *event.End
	}
	return event.Start.Before(s.until) && end.After(s.from)
}

func calendarWindow(values map[string]string) (calendarSpan, error) {
	from, err := time.Parse(time.RFC3339, values[paramCalendarFrom])
	if err != nil {
		return calendarSpan{}, errConnectorSlotUnchecked
	}
	until, err := time.Parse(time.RFC3339, values[paramCalendarTo])
	if err != nil {
		return calendarSpan{}, errConnectorSlotUnchecked
	}
	if _, ok := calendarZone(values[paramCalendarZone]); !ok {
		return calendarSpan{}, errConnectorSlotUnchecked
	}
	if until.Before(from) {
		return calendarSpan{}, errConnectorWindowReversed
	}
	if until.Sub(from) > maxCalendarWindow {
		return calendarSpan{}, errConnectorWindowTooLong
	}
	return calendarSpan{from: from, until: until}, nil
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
	window, windowErr := calendarWindow(request.Values)
	if errors.Is(windowErr, errConnectorWindowReversed) || errors.Is(windowErr, errConnectorWindowTooLong) {
		return contracts.Result{}, windowErr
	}
	read, err := v.readAgenda(ctx, v.caller(ctx), request.Target, windowValues(request.Values))
	if err != nil {
		return contracts.Result{}, err
	}
	agenda := agendaReport{Events: read.events, SnapshotAt: read.snapshotAt}
	if windowErr == nil && v.store != nil {
		runs, capped := v.scheduleAgenda(window)
		agenda.Events = append(agenda.Events, runs...)
		agenda.HiddenAtLeast = capped
	}
	slices.SortStableFunc(agenda.Events, func(a, b agendaEvent) int { return a.Start.Compare(b.Start) })
	if len(agenda.Events) > agendaLimit {
		agenda.Hidden = len(agenda.Events) - agendaLimit
		agenda.Events = agenda.Events[:agendaLimit]
	}
	if input.JSON {
		return connectorJSON(agenda)
	}
	zone, _ := calendarZone(request.Values[paramCalendarZone])
	return contracts.DataResult(v.agendaText(ctx, agenda, zone)), nil
}

func (v *connectorVerbs) readAgenda(ctx context.Context, caller connectors.Caller, target string, values map[string]string) (agendaRead, error) {
	result, err := v.service.Run(ctx, caller, connectors.Request{Operation: contracts.AgendaOperation, Target: target, Paths: make(map[string]string), Values: values, Local: make(map[string]string)})
	if err != nil {
		return agendaRead{}, v.runFailure(ctx, caller, target, err)
	}
	read := agendaRead{events: make([]agendaEvent, 0), snapshotAt: snapshotOf(result.Meta)}
	if len(result.Data) == 0 {
		return read, nil
	}
	var records []calendarEventRecord
	if err := json.Unmarshal(result.Data, &records); err != nil {
		return agendaRead{}, fmt.Errorf("%w: %w", errConnectorEventsRead, err)
	}
	for index := range records {
		read.events = append(read.events, records[index].agenda())
	}
	return read, nil
}

func snapshotOf(meta json.RawMessage) *time.Time {
	if len(meta) == 0 {
		return nil
	}
	var snapshot calendarSnapshotMeta
	if err := json.Unmarshal(meta, &snapshot); err != nil || snapshot.Source != calendarSnapshotSource {
		return nil
	}
	return &snapshot.SyncedAt
}

func (v *connectorVerbs) scheduleAgenda(window calendarSpan) ([]agendaEvent, bool) {
	var events []agendaEvent
	capped := false
	schedules := v.store.SnapshotSchedules()
	for index := range schedules {
		if schedules[index].Paused {
			continue
		}
		runs, more := scheduleRuns(schedules[index], window)
		events = append(events, runs...)
		capped = capped || more
	}
	return events, capped
}

func scheduleRuns(sched schedule.Schedule, window calendarSpan) ([]agendaEvent, bool) {
	run, err := schedule.FirstFrom(sched, window.from)
	var events []agendaEvent
	for ; err == nil && run.Before(window.until); run, err = schedule.Next(sched, run) {
		if len(events) == scheduleScanLimit {
			return events, true
		}
		events = append(events, agendaEvent{Title: sched.Name, Start: run, Origin: originSchedule})
	}
	return events, false
}

func (v *connectorVerbs) checkSlot(ctx context.Context, caller connectors.Caller, request connectors.Request) error {
	if !v.connector().Declares(contracts.CapabilityAgenda) {
		return nil
	}
	window, err := calendarWindow(request.Values)
	if err != nil {
		return err
	}
	read, err := v.readAgenda(ctx, caller, request.Target, windowValues(request.Values))
	if err != nil {
		return err
	}
	calendar := request.Paths[paramCalendarPath]
	if slices.ContainsFunc(read.events, func(event agendaEvent) bool { return event.Calendar == calendar && window.overlaps(event) }) {
		return errConnectorSlotTaken
	}
	return nil
}

func (v *connectorVerbs) keptAlready(ctx context.Context, caller connectors.Caller, request connectors.Request) (bool, error) {
	if !v.connector().Declares(contracts.CapabilityAgenda) {
		return false, nil
	}
	window, err := calendarWindow(request.Values)
	if err != nil {
		return false, err
	}
	read, err := v.readAgenda(ctx, caller, request.Target, windowValues(request.Values))
	if err != nil {
		return false, err
	}
	calendar := request.Paths[paramCalendarPath]
	title := request.Values[paramCalendarTitle]
	return slices.ContainsFunc(read.events, func(event agendaEvent) bool {
		return event.Calendar == calendar && event.Title == title && event.Start.Equal(window.from) && event.End != nil && event.End.Equal(window.until)
	}), nil
}

func (v *connectorVerbs) agendaText(ctx context.Context, agenda agendaReport, zone *time.Location) string {
	lines := make([]string, 0, len(agenda.Events))
	if agenda.SnapshotAt != nil {
		lines = append(lines, v.text(ctx, clitext.HostConnectorAgendaSnapshot, clitext.Params{clitext.ParamStart: agenda.SnapshotAt.In(zone).Format(time.RFC3339)}))
	}
	if len(agenda.Events) == 0 {
		lines = append(lines, v.text(ctx, clitext.HostConnectorAgendaEmpty, nil))
	}
	for _, event := range agenda.Events {
		lines = append(lines, v.agendaLine(ctx, event, zone))
	}
	if agenda.Hidden > 0 {
		var key clitext.Key = clitext.HostConnectorAgendaHidden
		if agenda.HiddenAtLeast {
			key = clitext.HostConnectorAgendaHiddenAtLeast
		}
		lines = append(lines, v.text(ctx, key, clitext.Params{clitext.ParamCount: agenda.Hidden}))
	}
	return strings.Join(lines, "\n")
}

func (v *connectorVerbs) agendaLine(ctx context.Context, event agendaEvent, zone *time.Location) string {
	params := clitext.Params{
		clitext.ParamStart:  event.Start.In(zone).Format(time.RFC3339),
		clitext.ParamTitle:  terminalText(event.Title),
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
