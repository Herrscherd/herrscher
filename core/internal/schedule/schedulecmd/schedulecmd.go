// Package schedulecmd is the commands about the schedules that hand a task to a session at a set time.
package schedulecmd

import (
	"context"
	"errors"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/schedule"
	"github.com/Herrscherd/herrscher/core/internal/schedule/scheduler"
)

// FamilyName is the family of the schedule commands.
const FamilyName = "schedule"

const (
	scheduleResource = contracts.Resource(FamilyName)

	paramName    = "name"
	paramSession = "session"
	paramAgent   = "agent"
	paramProject = "project"
	paramEvery   = "every"
	paramCron    = "cron"
	paramTask    = "task"
	paramGrace   = "grace"
)

// Needs is what the schedule commands work with.
type Needs struct {
	Messages *clitext.Messages
	Lang     func() i18n.Language
	Desk     *scheduler.Desk
	Now      func() (time.Time, error)
}

type commands struct {
	Needs
}

// Family returns the commands that write, list and fire the schedules.
func Family(needs Needs) (command.FamilyNode, error) {
	return commands{Needs: needs}.node()
}

func (c commands) node() (command.FamilyNode, error) {
	var failures []error
	name := func(text string) command.Name { return cli.TreeName(text, &failures) }
	node := command.Family(
		name(FamilyName), contracts.RoleOperator,
		command.Leaf(name("add"), contracts.EffectWrite, c.addRun).Access(scheduleResource).
			Param(paramName, clitext.CmdParamScheduleAddName, true).
			Param(paramSession, clitext.CmdParamScheduleAddSession, false).
			SessionParam(paramSession).
			Param(paramAgent, clitext.CmdParamScheduleAddAgent, false).
			Param(paramProject, clitext.CmdParamScheduleAddProject, false).
			Param(paramEvery, clitext.CmdParamScheduleAddEvery, false).
			Param(paramCron, clitext.CmdParamScheduleAddCron, false).
			Param(paramTask, clitext.CmdParamScheduleAddTask, true).
			Param(paramGrace, clitext.CmdParamScheduleAddGrace, false),
		command.Leaf(name("list"), contracts.EffectRead, c.listRun).Core(true).Role(contracts.RoleViewer).Sessions(command.SessionAll),
		command.Leaf(name("rm"), contracts.EffectWrite, c.rmRun).Access(scheduleResource).
			Param(paramName, clitext.CmdParamScheduleName, true),
		command.Leaf(name("pause"), contracts.EffectWrite, c.pauseRun).Access(scheduleResource).
			Param(paramName, clitext.CmdParamScheduleName, true),
		command.Leaf(name("resume"), contracts.EffectWrite, c.resumeRun).Access(scheduleResource).
			Param(paramName, clitext.CmdParamScheduleName, true),
		command.Leaf(name("run"), contracts.EffectSend, c.fireRun).Bound(scheduler.FireLimit).Access(scheduleResource).
			Param(paramName, clitext.CmdParamScheduleName, true),
	)
	if len(failures) > 0 {
		return command.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func (c commands) addRun(ctx context.Context, input command.Input) (contracts.Result, error) {
	now, err := c.Now()
	if err != nil {
		return contracts.Result{}, err
	}
	sched := scheduleOf(input)
	if err := c.Desk.Add(authz.PrincipalFrom(ctx), sched, now); err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(c.added(sched)), nil
}

func scheduleOf(input command.Input) schedule.Schedule {
	return schedule.Schedule{
		Name:    trimmed(input, paramName),
		Session: trimmed(input, paramSession),
		Agent:   trimmed(input, paramAgent),
		Project: trimmed(input, paramProject),
		Task:    input.Get(paramTask),
		Every:   trimmed(input, paramEvery),
		Cron:    trimmed(input, paramCron),
		Grace:   trimmed(input, paramGrace),
	}
}

func trimmed(input command.Input, param string) string {
	return strings.TrimSpace(input.Get(param))
}

func (c commands) added(sched schedule.Schedule) string {
	lang := c.Lang()
	text := c.Messages.For(lang)
	out := text.Text(clitext.HostScheduleScheduled, clitext.Params{clitext.ParamName: sched.Name, clitext.ParamCadence: cadenceOf(c.Messages, lang, sched)})
	if sched.Session != "" && !c.Desk.SessionLive(sched.Session) {
		out += text.Text(clitext.HostScheduleNoSession, clitext.Params{clitext.ParamName: sched.Session})
	}
	return out
}

func (c commands) listRun(_ context.Context, _ command.Input) (contracts.Result, error) {
	now, err := c.Now()
	if err != nil {
		return contracts.Result{}, err
	}
	rows := c.Desk.All()
	return cli.Rendered(cli.Rows(rows), func(messages *clitext.Messages, lang i18n.Language) (string, error) {
		return listing(messages, lang, rows, now), nil
	}), nil
}

func (c commands) rmRun(ctx context.Context, input command.Input) (contracts.Result, error) {
	name := trimmed(input, paramName)
	if err := c.Desk.Remove(authz.PrincipalFrom(ctx), name); err != nil {
		return contracts.Result{}, err
	}
	return c.said(clitext.HostScheduleRemoved, name), nil
}

func (c commands) pauseRun(ctx context.Context, input command.Input) (contracts.Result, error) {
	name := trimmed(input, paramName)
	if err := c.Desk.Pause(authz.PrincipalFrom(ctx), name); err != nil {
		return contracts.Result{}, err
	}
	return c.said(clitext.HostSchedulePaused, name), nil
}

func (c commands) resumeRun(ctx context.Context, input command.Input) (contracts.Result, error) {
	now, err := c.Now()
	if err != nil {
		return contracts.Result{}, err
	}
	name := trimmed(input, paramName)
	if err := c.Desk.Resume(authz.PrincipalFrom(ctx), name, now); err != nil {
		return contracts.Result{}, err
	}
	return c.said(clitext.HostScheduleResumed, name), nil
}

func (c commands) fireRun(ctx context.Context, input command.Input) (contracts.Result, error) {
	name := trimmed(input, paramName)
	if err := c.Desk.Fire(ctx, authz.PrincipalFrom(ctx), name); err != nil {
		return contracts.Result{}, err
	}
	return c.said(clitext.HostScheduleFired, name), nil
}

func (c commands) said(key clitext.Key, name string) contracts.Result {
	return contracts.DataResult(c.Messages.For(c.Lang()).Text(key, clitext.Params{clitext.ParamName: name}))
}
