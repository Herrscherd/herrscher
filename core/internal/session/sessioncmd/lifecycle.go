package sessioncmd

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
	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/internal/session/workplace"
	"github.com/Herrscherd/herrscher/core/internal/slug"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	paramProject = "project"
	paramRepo    = "repo"
	paramBase    = "base"
	paramVendor  = "vendor"
	paramModel   = "model"
	paramCmd     = "cmd"
	paramEffort  = "effort"
	paramForce   = "force"
	paramTo      = "to"
	paramHandoff = "handoff"
	paramMode    = "mode"
)

var errMissingTo = localized.NewSentinel(clitext.HostErrMissingTo, "missing to")

// LifecycleNeeds is what the commands that open, change and close the sessions ask of their host. WriteLimit is how long the folders of the sessions may take to be written again.
type LifecycleNeeds struct {
	Messages   *clitext.Messages
	Language   func() i18n.Language
	Desk       *lifecycle.Desk
	WriteLimit time.Duration
}

type leafNamer func(text string) contracts.Name

func namedLeaves(build func(name leafNamer) []contracts.Command) ([]contracts.Command, error) {
	var failures []error
	commands := build(func(text string) contracts.Name { return cli.TreeName(text, &failures) })
	if len(failures) > 0 {
		return nil, errors.Join(failures...)
	}
	return commands, nil
}

// LifecycleCommands returns the commands that open, close, archive, resume, relaunch and switch a session.
func LifecycleCommands(needs LifecycleNeeds) ([]contracts.Command, error) {
	return namedLeaves(func(name leafNamer) []contracts.Command {
		return []contracts.Command{
			createLeaf(name("create"), needs),
			contracts.Leaf(name("close"), contracts.EffectWrite, needs.close).
				Bound(lifecycle.RoomWait+workplace.CloneTimeout+lifecycle.StopGrace).
				Role(contracts.RoleOperator).Sessions(contracts.SessionAll).Stewards(contracts.SessionAll).
				Access(authz.SessionResource).Lifecycle(true).Unnamed(true).SessionParam(paramName).
				Param(paramName, clitext.CmdParamSessionName, true).
				Param(paramForce, clitext.CmdParamSessionCloseForce, false),
			contracts.Leaf(name("archive"), contracts.EffectWrite, needs.archive).
				Bound(lifecycle.RoomWait+lifecycle.StopGrace).
				Role(contracts.RoleOperator).Sessions(contracts.SessionAll).Stewards(contracts.SessionAll).
				Access(authz.SessionResource).Lifecycle(true).Unnamed(true).SessionParam(paramName).
				Param(paramName, clitext.CmdParamSessionName, true),
			contracts.Leaf(name("resume"), contracts.EffectWrite, needs.resume).
				Bound(lifecycle.RoomWait+lifecycle.StopGrace).
				Role(contracts.RoleOperator).Sessions(contracts.SessionAsks).Stewards(contracts.SessionAll).
				Access(authz.SessionResource).SessionParam(paramName).
				Param(paramName, clitext.CmdParamSessionName, true),
			contracts.Leaf(name("relaunch"), contracts.EffectWrite, needs.relaunch).
				Bound(lifecycle.RoomWait+lifecycle.StopGrace).
				Role(contracts.RoleOperator).Sessions(contracts.SessionAsks).Stewards(contracts.SessionAll).
				Access(authz.SessionResource).SessionParam(paramName).
				Param(paramName, clitext.CmdParamSessionName, true),
			contracts.Leaf(name("switch"), contracts.EffectAdmin, needs.switchBackend).
				Bound(needs.WriteLimit).
				Role(contracts.RoleOperator).Sessions(contracts.SessionAsks).Stewards(contracts.SessionAll).
				Access(authz.SessionResource).SessionParam(paramName).
				Param(paramName, clitext.CmdParamSessionName, true).
				Param(paramVendor, clitext.CmdParamSessionSwitchVendor, true).
				Param(paramCmd, clitext.CmdParamSessionSwitchCmd, true).CommandLine().
				Param(paramModel, clitext.CmdParamSessionSwitchModel, false).
				Param(paramHandoff, clitext.CmdParamSessionSwitchHandoff, false),
			contracts.Leaf(name("effort"), contracts.EffectAdmin, needs.effort).
				Bound(needs.WriteLimit).
				Role(contracts.RoleOperator).Sessions(contracts.SessionAsks).Stewards(contracts.SessionAll).
				Access(authz.SessionResource).SessionParam(paramName).
				Param(paramName, clitext.CmdParamSessionName, true).
				Param(paramEffort, clitext.CmdParamSessionEffortLevel, true),
		}
	})
}

// SettingCommands returns the commands that change the project, the name and the approval mode of a session.
func SettingCommands(needs LifecycleNeeds) ([]contracts.Command, error) {
	return namedLeaves(func(name leafNamer) []contracts.Command {
		return []contracts.Command{
			contracts.Leaf(name("set-project"), contracts.EffectWrite, needs.setProject).Role(contracts.RoleOperator).Access(authz.SessionResource).SessionParam(paramName).
				Param(paramName, clitext.CmdParamSessionSetProjectName, true).
				Param(paramProject, clitext.CmdParamSessionSetProjectProject, true),
			contracts.Leaf(name("rename"), contracts.EffectWrite, needs.rename).Role(contracts.RoleOperator).Access(authz.SessionResource).SessionParam(paramName).
				Param(paramName, clitext.CmdParamSessionName, true).
				Param(paramTo, clitext.CmdParamSessionRenameTo, true),
			contracts.Leaf(name("set-mode"), contracts.EffectAdmin, needs.setMode).Role(contracts.RoleOperator).Access(authz.SessionResource).SessionParam(paramName).
				Bound(needs.WriteLimit).HumanDecides(decidesByPerson).
				Param(paramName, clitext.CmdParamSessionName, true).
				Param(paramMode, clitext.CmdParamSessionSetModeMode, true),
		}
	})
}

func decidesByPerson([]string) bool {
	return true
}

// OpenProject returns the command that gives a session without a project the folder of one, under the name that name gives it.
func OpenProject(name func(verb string) contracts.Name, needs LifecycleNeeds) contracts.LeafNode {
	return contracts.Leaf(name("open-project"), contracts.EffectWrite, needs.openProject).
		Bound(workplace.CloneTimeout+lifecycle.StopGrace).Role(contracts.RoleOperator).Access(authz.SessionResource).
		Sessions(contracts.SessionOwn).Stewards(contracts.SessionOwn).Unnamed(true).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionOpenProjectName, true).
		Param(paramProject, clitext.CmdParamSessionSetProjectProject, true).
		Param(paramRepo, clitext.CmdParamSessionCreateRepo, false).
		Param(paramBase, clitext.CmdParamSessionOpenProjectBase, false)
}

func (n LifecycleNeeds) text(key clitext.Key, params clitext.Params) string {
	return n.Messages.Line(n.Language(), key, params)
}

func (n LifecycleNeeds) causeDetail(cause error) string {
	return n.Messages.CauseDetail(n.Language(), cause)
}

func quoted(value string) string {
	return fmt.Sprintf("%#q", value)
}

func (n LifecycleNeeds) close(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name, given := input.Lookup(paramName)
	if !given {
		return contracts.Result{}, errMissingName
	}
	closed, err := n.Desk.Close(ctx, name, input.Bool(paramForce))
	if err != nil {
		return contracts.Result{}, err
	}
	note := n.channelsNote(closed.Channels) + n.setAsideNote(name, closed.SetAside)
	if closed.Retired != "" {
		note += "\n" + closed.Retired
	}
	if note == "" {
		return contracts.NoticeResult(contracts.Notice{Code: contracts.CodeSessionClosed, Args: []contracts.Arg{contracts.Text("Name", name)}}), nil
	}
	return contracts.DataResult(n.text(clitext.SessionClosed, clitext.Params{clitext.ParamName: name}) + note), nil
}

func (n LifecycleNeeds) channelsNote(left []error) string {
	var note strings.Builder
	for _, cause := range left {
		note.WriteString("\n" + n.text(clitext.SessionChannelLeftOpen, nil) + n.causeDetail(cause))
	}
	return note.String()
}

func (n LifecycleNeeds) setAsideNote(session string, count int) string {
	if count == 0 {
		return ""
	}
	return "\n" + n.text(clitext.SessionProjectionSetAside, clitext.Params{clitext.ParamName: quoted(session), clitext.ParamCount: count})
}

func (n LifecycleNeeds) archive(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name, given := input.Lookup(paramName)
	if !given {
		return contracts.Result{}, errMissingName
	}
	archived, err := n.Desk.Archive(ctx, name)
	if err != nil {
		return contracts.Result{}, err
	}
	note := n.channelsNote(archived.Channels)
	if archived.Kept > 0 {
		note += "\n" + n.text(clitext.SessionArchiveKept, clitext.Params{clitext.ParamCount: archived.Kept})
	}
	return contracts.DataResult(n.text(clitext.SessionArchived, clitext.Params{clitext.ParamName: name}) + note), nil
}

func (n LifecycleNeeds) resume(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name, given := input.Lookup(paramName)
	if !given {
		return contracts.Result{}, errMissingName
	}
	if err := n.Desk.Resume(ctx, name); err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(n.text(clitext.SessionResumed, clitext.Params{clitext.ParamName: name})), nil
}

func (n LifecycleNeeds) rename(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name, given := input.Lookup(paramName)
	if !given {
		return contracts.Result{}, errMissingName
	}
	raw, given := input.Lookup(paramTo)
	if !given {
		return contracts.Result{}, errMissingTo
	}
	target := slug.Of(raw)
	if target == "" {
		return contracts.Result{}, n.invalid(paramName, raw, clitext.SessionHintName, nil)
	}
	renamed, err := n.Desk.Rename(ctx, name, target)
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(n.renamedText(renamed)), nil
}

func (n LifecycleNeeds) renamedText(renamed lifecycle.Renamed) string {
	if renamed.Same {
		return n.text(clitext.SessionRenameSameName, clitext.Params{clitext.ParamName: renamed.From})
	}
	from := quoted(renamed.From)
	text := n.text(clitext.SessionRenamed, clitext.Params{clitext.ParamName: renamed.From, clitext.ParamTo: renamed.To}) + n.setAsideNote(renamed.From, renamed.SetAside)
	if left := renamed.Left.Transcript; left != nil {
		text += "\n" + n.text(clitext.SessionTranscriptLeft, clitext.Params{clitext.ParamName: from}) + n.causeDetail(left)
	}
	if left := renamed.Left.Participants; left != nil {
		text += "\n" + n.text(clitext.SessionParticipantsLeft, clitext.Params{clitext.ParamName: from}) + n.causeDetail(left)
	}
	if renamed.Schedule != "" {
		text += "\n" + n.text(clitext.SessionScheduleOwnsSession, clitext.Params{clitext.ParamSchedule: quoted(renamed.Schedule), clitext.ParamName: from})
	}
	return text
}

type relaunchedView struct {
	Name                string `json:"name"`
	ResumesConversation bool   `json:"resumesConversation"`
}

func (n LifecycleNeeds) relaunch(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name, given := input.Lookup(paramName)
	if !given {
		return contracts.Result{}, errMissingName
	}
	relaunched, err := n.Desk.Relaunch(ctx, name)
	if err != nil {
		return contracts.Result{}, err
	}
	var key clitext.Key = clitext.SessionRelaunchedFresh
	if relaunched.ResumesConversation {
		key = clitext.SessionRelaunchedKept
	}
	view := relaunchedView{Name: name, ResumesConversation: relaunched.ResumesConversation}
	return shown(view, n.text(key, clitext.Params{clitext.ParamName: name})), nil
}
