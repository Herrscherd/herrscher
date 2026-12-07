package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
)

const (
	freeOperation        = "free"
	paramCalendarMinutes = "minutes"
	freeMinutesFloor     = 1
	freeMinutesCeiling   = 24 * 60
	scheduleRunBlock     = time.Minute
)

var (
	errConnectorFreeRead       = errors.New("the free slots of the calendar cannot be read")
	errConnectorMinutesInvalid = errors.New("the minutes must be a whole number between 1 and 1440")
	errConnectorScheduleCapped = errors.New("too many scheduled runs in this window to subtract them: narrow the window with from and to")
)

type freeSpan struct {
	start time.Time
	end   time.Time
}

type freeSlot struct {
	Start   time.Time `json:"start"`
	End     time.Time `json:"end"`
	Minutes int       `json:"minutes"`
}

type pluginFreeSlot struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

func (v *connectorVerbs) freeOf(ctx context.Context, spec contracts.OperationSpec, input contracts.Input) (contracts.Result, error) {
	request, err := v.request(spec, input)
	if err != nil {
		return contracts.Result{}, err
	}
	window, err := calendarWindow(request.Values)
	if err != nil {
		return contracts.Result{}, err
	}
	minimum, err := freeMinimum(request.Values[paramCalendarMinutes])
	if err != nil {
		return contracts.Result{}, err
	}
	caller := v.caller(ctx)
	spans, err := v.readFree(ctx, caller, request.Target, request.Values)
	if err != nil {
		return contracts.Result{}, err
	}
	if v.store != nil {
		runs, capped := v.scheduleAgenda(window)
		if capped {
			return contracts.Result{}, errConnectorScheduleCapped
		}
		spans = subtractRuns(spans, runs)
	}
	slots := slotsAtLeast(spans, minimum)
	if input.JSON {
		return connectorJSON(slots)
	}
	zone, _ := calendarZone(request.Values[paramCalendarZone])
	return contracts.DataResult(v.freeText(ctx, slots, zone)), nil
}

func freeMinimum(raw string) (time.Duration, error) {
	minutes, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || minutes < freeMinutesFloor || minutes > freeMinutesCeiling {
		return 0, errConnectorMinutesInvalid
	}
	return time.Duration(minutes) * time.Minute, nil
}

func (v *connectorVerbs) readFree(ctx context.Context, caller connectors.Caller, target string, values map[string]string) ([]freeSpan, error) {
	probe := windowValues(values)
	probe[paramCalendarMinutes] = strconv.Itoa(freeMinutesFloor)
	result, err := v.service.Run(ctx, caller, connectors.Request{Operation: freeOperation, Target: target, Paths: make(map[string]string), Values: probe, Local: make(map[string]string)})
	if err != nil {
		return nil, v.runFailure(ctx, caller, target, err)
	}
	if len(result.Data) == 0 {
		return nil, nil
	}
	var slots []pluginFreeSlot
	if err := json.Unmarshal(result.Data, &slots); err != nil {
		return nil, fmt.Errorf("%w: %w", errConnectorFreeRead, err)
	}
	spans := make([]freeSpan, 0, len(slots))
	for _, slot := range slots {
		spans = append(spans, freeSpan{start: slot.Start, end: slot.End})
	}
	return spans, nil
}

func subtractRuns(spans []freeSpan, runs []agendaEvent) []freeSpan {
	free := slices.Clone(spans)
	for _, run := range runs {
		free = cutSpans(free, run.Start, run.Start.Add(scheduleRunBlock))
	}
	return free
}

func cutSpans(spans []freeSpan, from, until time.Time) []freeSpan {
	var kept []freeSpan
	for _, span := range spans {
		if !span.start.Before(until) || !span.end.After(from) {
			kept = append(kept, span)
			continue
		}
		if span.start.Before(from) {
			kept = append(kept, freeSpan{start: span.start, end: from})
		}
		if span.end.After(until) {
			kept = append(kept, freeSpan{start: until, end: span.end})
		}
	}
	return kept
}

func slotsAtLeast(spans []freeSpan, minimum time.Duration) []freeSlot {
	slots := make([]freeSlot, 0, len(spans))
	for _, span := range spans {
		length := span.end.Sub(span.start)
		if length < minimum {
			continue
		}
		slots = append(slots, freeSlot{Start: span.start, End: span.end, Minutes: int(length / time.Minute)})
	}
	return slots
}

func (v *connectorVerbs) freeText(ctx context.Context, slots []freeSlot, zone *time.Location) string {
	if len(slots) == 0 {
		return v.text(ctx, clitext.HostConnectorFreeEmpty, nil)
	}
	lines := make([]string, 0, len(slots))
	for _, slot := range slots {
		lines = append(lines, v.text(ctx, clitext.HostConnectorFreeSlot, clitext.Params{
			clitext.ParamStart:   slot.Start.In(zone).Format(time.RFC3339),
			clitext.ParamEnd:     slot.End.In(zone).Format(time.RFC3339),
			clitext.ParamMinutes: slot.Minutes,
		}))
	}
	return strings.Join(lines, "\n")
}
