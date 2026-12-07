package host

import (
	"context"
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
	verbPrepare         = "prepare"
	paramConnectorEvent = "event"
	paramConnectorLead  = "lead"
	preparePrefix       = "prepare-"
	defaultPrepareLead  = 30 * time.Minute
	prepareHorizon      = 30 * 24 * time.Hour
)

var (
	errConnectorEventMissing   = errors.New("name the event with --event: the events of the calendar print its id with --json")
	errConnectorEventNotFound  = errors.New("no event of that identifier starts in the next 30 days")
	errConnectorLeadInvalid    = errors.New("the lead must be a positive duration, e.g. 30m")
	errConnectorPrepareSession = errors.New("name the session that receives the preparation with --session")
	errConnectorPreparePast    = errors.New("the preparation would fall before now: the event starts too soon for this lead")
)

func (v *connectorVerbs) preparable() bool {
	return v.connector().Declares(contracts.CapabilityAgenda)
}

func (v *connectorVerbs) prepareCommand() contracts.Cmd {
	return contracts.New(v.family, verbPrepare).Help(clitext.CmdHelpConnectorPrepare).
		ValueParam(v.family, clitext.CmdParamConnectorInstance, false).
		ValueParam(paramConnectorEvent, clitext.CmdParamConnectorEvent, true).
		ValueParam(paramSession, clitext.CmdParamConnectorPrepareSession, true).
		ValueParam(paramConnectorLead, clitext.CmdParamConnectorLead, false).
		Do(v.prepare)
}

func (v *connectorVerbs) prepare(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	instance, err := v.instanceOf(input)
	if err != nil {
		return contracts.Result{}, err
	}
	eventID := strings.TrimSpace(input.Get(paramConnectorEvent))
	if eventID == "" {
		return contracts.Result{}, errConnectorEventMissing
	}
	session := strings.TrimSpace(input.Get(paramSession))
	if session == "" {
		return contracts.Result{}, errConnectorPrepareSession
	}
	lead, err := prepareLead(input.Get(paramConnectorLead))
	if err != nil {
		return contracts.Result{}, err
	}
	now, err := currentScheduleTime(v.hosts)
	if err != nil {
		return contracts.Result{}, err
	}
	if _, held := v.store.FindSession(session); !held {
		return contracts.Result{}, &NotFoundError{Kind: kindSession, Name: session}
	}
	event, err := v.findEvent(ctx, v.caller(ctx), instance, eventID, now)
	if err != nil {
		return contracts.Result{}, err
	}
	fireAt := event.Start.Add(-lead)
	if !fireAt.After(now) {
		return contracts.Result{}, errConnectorPreparePast
	}
	sched := schedule.Schedule{
		Name:      preparePrefix + eventID,
		Session:   session,
		Task:      v.text(ctx, clitext.HostConnectorPrepareTask, clitext.Params{clitext.ParamTitle: untrustedTitle(event.Title), clitext.ParamStart: event.Start.Format(time.RFC3339)}),
		At:        fireAt.UTC().Format(time.RFC3339),
		CreatedAt: now.UTC().Format(time.RFC3339),
	}
	if err := checkNewSchedule(v.store, nil, sched, now); err != nil {
		return contracts.Result{}, err
	}
	if err := v.store.PutSchedule(sched); err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(v.text(ctx, clitext.HostConnectorPrepared, clitext.Params{clitext.ParamName: sched.Name, clitext.ParamWhen: sched.At, clitext.ParamSession: session})), nil
}

var eventTitleDelimiters = strings.NewReplacer("<", "[", ">", "]")

func untrustedTitle(title string) string {
	return eventTitleDelimiters.Replace(strings.Join(strings.Fields(title), " "))
}

func prepareLead(raw string) (time.Duration, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return defaultPrepareLead, nil
	}
	lead, err := time.ParseDuration(raw)
	if err != nil || lead <= 0 {
		return 0, errConnectorLeadInvalid
	}
	return lead, nil
}

func (v *connectorVerbs) findEvent(ctx context.Context, caller connectors.Caller, instance, eventID string, now time.Time) (agendaEvent, error) {
	values := map[string]string{
		paramCalendarFrom: now.UTC().Format(time.RFC3339),
		paramCalendarTo:   now.Add(prepareHorizon).UTC().Format(time.RFC3339),
		paramCalendarZone: "",
	}
	read, err := v.readAgenda(ctx, caller, instance, values)
	if err != nil {
		return agendaEvent{}, err
	}
	index := slices.IndexFunc(read.events, func(event agendaEvent) bool { return event.ID == eventID })
	if index < 0 {
		return agendaEvent{}, errConnectorEventNotFound
	}
	return read.events[index], nil
}
