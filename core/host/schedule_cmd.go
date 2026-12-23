package host

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/schedule"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const scheduleResource = contracts.Resource(nsSchedule)

func mountScheduleFamily(reg *cli.Registry, messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State, agents agentLookup, slot *schedulerSlot) error {
	node, err := scheduleFamilyNode(messages, cliMessages, lang, store, agents, slot)
	if err != nil {
		return err
	}
	return mountNative(reg, node)
}

func scheduleFamilyNode(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State, agents agentLookup, slot *schedulerSlot) (contracts.FamilyNode, error) {
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	node := contracts.Family(
		name(nsSchedule), contracts.RoleOperator,
		contracts.Leaf(name("add"), contracts.EffectWrite, scheduleAddRun(messages, cliMessages, lang, store, agents)).Access(scheduleResource).
			Param(paramName, clitext.CmdParamScheduleAddName, true).
			Param(paramSession, clitext.CmdParamScheduleAddSession, false).
			SessionParam(paramSession).
			Param(paramAgent, clitext.CmdParamScheduleAddAgent, false).
			Param("project", clitext.CmdParamScheduleAddProject, false).
			Param("every", clitext.CmdParamScheduleAddEvery, false).
			Param("cron", clitext.CmdParamScheduleAddCron, false).
			Param("task", clitext.CmdParamScheduleAddTask, true).
			Param("grace", clitext.CmdParamScheduleAddGrace, false),
		contracts.Leaf(name("list"), contracts.EffectRead, scheduleListRun(messages, store)).Role(contracts.RoleViewer).Sessions(contracts.SessionAll),
		contracts.Leaf(name("rm"), contracts.EffectWrite, scheduleRmRun(cliMessages, lang, store)).Access(scheduleResource).
			Param(paramName, clitext.CmdParamScheduleName, true),
		contracts.Leaf(name("pause"), contracts.EffectWrite, schedulePauseRun(messages, cliMessages, lang, store, true)).Access(scheduleResource).
			Param(paramName, clitext.CmdParamScheduleName, true),
		contracts.Leaf(name("resume"), contracts.EffectWrite, schedulePauseRun(messages, cliMessages, lang, store, false)).Access(scheduleResource).
			Param(paramName, clitext.CmdParamScheduleName, true),
		contracts.Leaf(name("run"), contracts.EffectSend, scheduleRunRun(cliMessages, lang, store, slot)).Bound(fireTimeout).Access(scheduleResource).
			Param(paramName, clitext.CmdParamScheduleName, true),
	)
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func scheduleAddRun(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State, agents agentLookup) func(context.Context, contracts.Input) (contracts.Result, error) {
	return func(cmdCtx context.Context, input contracts.Input) (contracts.Result, error) {
		now, err := currentScheduleTime(messages)
		if err != nil {
			return contracts.Result{}, err
		}
		return cli.Data(addSchedule(cmdCtx, cliMessages, lang(), store, agents, input, now))
	}
}

func currentScheduleTime(messages *hostMessages) (time.Time, error) {
	clock, err := schedulerClock()
	if err != nil {
		return time.Time{}, wrapHost(messages, err, msgServeSchedulerClock, nil)
	}
	return clock(), nil
}

func addSchedule(ctx context.Context, cliMessages *clitext.Messages, lang i18n.Language, store *state.State, agents agentLookup, input contracts.Input, now time.Time) (string, error) {
	sched := schedule.Schedule{
		Name:      strings.TrimSpace(input.Get(paramName)),
		Session:   strings.TrimSpace(input.Get(paramSession)),
		Agent:     strings.TrimSpace(input.Get(paramAgent)),
		Project:   strings.TrimSpace(input.Get("project")),
		Task:      input.Get("task"),
		Every:     strings.TrimSpace(input.Get("every")),
		Cron:      strings.TrimSpace(input.Get("cron")),
		Grace:     strings.TrimSpace(input.Get("grace")),
		CreatedAt: now.UTC().Format(time.RFC3339),
	}
	if err := checkNewSchedule(agents, sched, now); err != nil {
		return "", err
	}
	projectName, projectID, err := resolveScheduleProject(store, sched)
	if err != nil {
		return "", err
	}
	if writerErr := requireScheduleWriter(store, principalOf(ctx), projectName); writerErr != nil {
		return "", writerErr
	}
	creator, err := store.ActorOfPrincipal(principalOf(ctx).ID)
	if err != nil {
		return "", err
	}
	sched.CreatedBy = creator.Label()
	sched.ProjectID = projectID
	if err := store.AddSchedule(sched); err != nil {
		if errors.Is(err, state.ErrScheduleExists) {
			return "", &scheduleExistsError{Name: sched.Name}
		}
		return "", err
	}
	text := replyText(cliMessages, lang)
	out := text.Text(clitext.HostScheduleScheduled, clitext.Params{clitext.ParamName: sched.Name, clitext.ParamCadence: cadenceOf(cliMessages, lang, sched)})
	if sched.Session != "" && !sessionKnown(store, sched.Session) {
		out += text.Text(clitext.HostScheduleNoSession, clitext.Params{clitext.ParamName: sched.Session})
	}
	return out, nil
}

func resolveScheduleProject(store *state.State, sched schedule.Schedule) (string, string, error) {
	name := scheduleProjectName(store, sched)
	if name == "" {
		return "", "", nil
	}
	project, ok := store.FindProject(name)
	if !ok {
		return "", "", &NotFoundError{Kind: kindProject, Name: name}
	}
	return project.Name, project.ID, nil
}

func scheduleProjectName(store *state.State, sched schedule.Schedule) string {
	if sched.Project != "" {
		return sched.Project
	}
	return store.SessionProjectName(sched.Session)
}

func requireScheduleManager(store *state.State, principal authz.Principal, name string) error {
	sched, ok := scheduleNamed(store, name)
	if !ok {
		return nil
	}
	return requireScheduleWriter(store, principal, scheduleProjectName(store, sched))
}

func scheduleNamed(store *state.State, name string) (schedule.Schedule, bool) {
	schedules := store.SnapshotSchedules()
	for idx := range schedules {
		if schedules[idx].Name == name {
			return schedules[idx], true
		}
	}
	return schedule.Schedule{}, false
}

func requireScheduleWriter(store *state.State, principal authz.Principal, project string) error {
	if project == "" || principal.ID == authz.LocalPrincipal {
		return nil
	}
	actor, err := store.ActorOfPrincipal(principal.ID)
	if err != nil {
		return err
	}
	return projectRoleFault(store.RequireProjectRole(project, actor, state.ProjectRoleWrite))
}

func checkNewSchedule(agents agentLookup, definition schedule.Schedule, now time.Time) error {
	if err := schedule.Validate(definition, now); err != nil {
		return err
	}
	if definition.Agent != "" {
		if _, ok := agents.Get(definition.Agent); !ok {
			return &UnknownError{Kind: kindAgent, Name: definition.Agent}
		}
	}
	return nil
}

func scheduleListRun(messages *hostMessages, store *state.State) func(context.Context, contracts.Input) (contracts.Result, error) {
	return func(_ context.Context, input contracts.Input) (contracts.Result, error) {
		now, err := currentScheduleTime(messages)
		if err != nil {
			return contracts.Result{}, err
		}
		return contracts.DataResult(scheduleListing{rows: store.SnapshotSchedules(), now: now}), nil
	}
}

type scheduleListing struct {
	rows []schedule.Schedule
	now  time.Time
}

func (l scheduleListing) MarshalJSON() ([]byte, error) {
	return jsonRows[schedule.Schedule](l.rows).MarshalJSON()
}

func (l scheduleListing) RenderText(cliMessages *clitext.Messages, lang i18n.Language) (string, error) {
	return listSchedules(cliMessages, lang, l.rows, l.now), nil
}

func listSchedules(cliMessages *clitext.Messages, lang i18n.Language, rows []schedule.Schedule, now time.Time) string {
	if len(rows) == 0 {
		return replyText(cliMessages, lang).Text(clitext.HostScheduleNone, nil)
	}
	var body strings.Builder
	for index := range rows {
		row := rows[index]
		fmt.Fprintf(&body, "%s\t%s\t%s\t%s\t%s\t%s\n",
			row.Name, targetOf(row), cadenceOf(cliMessages, lang, row), scheduleStatus(cliMessages, lang, row), lastRunOf(cliMessages, lang, row), nextWindowOf(cliMessages, lang, row, now))
	}
	return strings.TrimRight(body.String(), "\n")
}

func scheduleStatus(cliMessages *clitext.Messages, lang i18n.Language, sched schedule.Schedule) string {
	var key clitext.Key = clitext.HostScheduleLive
	if sched.Paused {
		key = clitext.HostScheduleStatusPaused
	}
	return replyText(cliMessages, lang).Text(key, nil)
}

func lastRunOf(cliMessages *clitext.Messages, lang i18n.Language, sched schedule.Schedule) string {
	when := replyText(cliMessages, lang).Text(clitext.HostScheduleNever, nil)
	if sched.LastRun != "" {
		when = sched.LastRun
	}
	return replyText(cliMessages, lang).Text(clitext.HostScheduleLastRun, clitext.Params{clitext.ParamWhen: when})
}

func nextWindowOf(cliMessages *clitext.Messages, lang i18n.Language, sched schedule.Schedule, now time.Time) string {
	text := replyText(cliMessages, lang)
	switch {
	case sched.Paused:
		return text.Text(clitext.HostScheduleNextRun, clitext.Params{clitext.ParamWhen: "-"})
	case schedule.Due(sched, now):
		return text.Text(clitext.HostScheduleNextRun, clitext.Params{clitext.ParamWhen: text.Text(clitext.HostScheduleDue, nil)})
	}
	when, err := schedule.NextWindow(sched)
	if err != nil {
		return text.Text(clitext.HostScheduleNextRun, clitext.Params{clitext.ParamWhen: text.Text(clitext.HostScheduleUnknown, nil)})
	}
	return text.Text(clitext.HostScheduleNextRun, clitext.Params{clitext.ParamWhen: when.Format(time.RFC3339)})
}

func scheduleRmRun(cliMessages *clitext.Messages, lang languageSource, store *state.State) func(context.Context, contracts.Input) (contracts.Result, error) {
	return func(cmdCtx context.Context, in contracts.Input) (contracts.Result, error) {
		name := strings.TrimSpace(in.Get(paramName))
		actor, err := store.ActorOfPrincipal(principalOf(cmdCtx).ID)
		if err != nil {
			return contracts.Result{}, err
		}
		ok, err := store.RemoveSchedule(name, actor)
		if err != nil {
			return contracts.Result{}, projectRoleFault(err)
		}
		if !ok {
			return contracts.Result{}, &NotFoundError{Kind: kindSchedule, Name: name}
		}
		return contracts.DataResult(replyText(cliMessages, lang()).Text(clitext.HostScheduleRemoved, clitext.Params{clitext.ParamName: name})), nil
	}
}

func schedulePauseRun(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State, paused bool) func(context.Context, contracts.Input) (contracts.Result, error) {
	return func(cmdCtx context.Context, input contracts.Input) (contracts.Result, error) {
		name := strings.TrimSpace(input.Get(paramName))
		actor, err := store.ActorOfPrincipal(principalOf(cmdCtx).ID)
		if err != nil {
			return contracts.Result{}, err
		}
		now, err := currentScheduleTime(messages)
		if err != nil {
			return contracts.Result{}, err
		}
		return cli.Data(setSchedulePaused(cliMessages, lang(), store, paused, name, actor, now))
	}
}

func setSchedulePaused(cliMessages *clitext.Messages, lang i18n.Language, store *state.State, paused bool, name string, actor state.Actor, now time.Time) (string, error) {
	ok, err := store.SetSchedulePaused(name, paused, actor)
	if err != nil {
		return "", projectRoleFault(err)
	}
	if !ok {
		return "", &NotFoundError{Kind: kindSchedule, Name: name}
	}
	if !paused {
		if err := store.StampScheduleRun(name, now.UTC().Format(time.RFC3339)); err != nil {
			return "", err
		}
	}
	var key clitext.Key = clitext.HostScheduleResumed
	if paused {
		key = clitext.HostSchedulePaused
	}
	return replyText(cliMessages, lang).Text(key, clitext.Params{clitext.ParamName: name}), nil
}

func scheduleRunRun(cliMessages *clitext.Messages, lang languageSource, store *state.State, slot *schedulerSlot) func(context.Context, contracts.Input) (contracts.Result, error) {
	return func(cmdCtx context.Context, in contracts.Input) (contracts.Result, error) {
		name := strings.TrimSpace(in.Get(paramName))
		if err := requireScheduleManager(store, principalOf(cmdCtx), name); err != nil {
			return contracts.Result{}, err
		}
		if slot == nil || slot.sched == nil {
			return contracts.Result{}, &noDaemonToFireError{Name: name}
		}
		if err := slot.sched.fireNow(cmdCtx, name); err != nil {
			return contracts.Result{}, err
		}
		return contracts.DataResult(replyText(cliMessages, lang()).Text(clitext.HostScheduleFired, clitext.Params{clitext.ParamName: name})), nil
	}
}

func sessionKnown(st *state.State, name string) bool {
	sessions := st.SnapshotSessions()
	for idx := range sessions {
		sess := sessions[idx]
		if sess.Name == name && !sess.Archived {
			return true
		}
	}
	return false
}

func targetOf(definition schedule.Schedule) string {
	if definition.Session != "" {
		return "session:" + definition.Session
	}
	return "agent:" + definition.Agent
}

func cadenceOf(cliMessages *clitext.Messages, lang i18n.Language, definition schedule.Schedule) string {
	text := replyText(cliMessages, lang)
	if definition.Every != "" {
		return text.Text(clitext.HostScheduleEvery, clitext.Params{clitext.ParamEvery: definition.Every})
	}
	return text.Text(clitext.HostScheduleCron, clitext.Params{clitext.ParamCron: definition.Cron})
}
