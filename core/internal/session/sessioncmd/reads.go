package sessioncmd

import (
	"context"
	"fmt"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

const (
	verbList    = "list"
	verbWho     = "who"
	verbLog     = "log"
	verbHistory = "history"
	verbGetMode = "get-mode"

	paramLimit = "limit"
	paramSince = "since"
)

// Roster reads the recorded sessions. A detailed row also reads what is slow to know.
type Roster interface {
	Entries() []roster.Entry
	Rows() []protocol.SessionRow
	DetailedRows(ctx context.Context) []protocol.SessionRow
	Row(name string) (protocol.SessionRow, bool)
	DetailedRow(ctx context.Context, name string) (protocol.SessionRow, bool)
	Participants(name string) []string
	Mode(name string) (string, bool)
}

// Conversations reads what was said in a session.
type Conversations interface {
	Conversation(name string) ([]transcripts.Entry, bool)
	LastEntries(name string, limit int) []transcripts.Entry
}

// ReadNeeds is what the commands that read a session ask of their host.
type ReadNeeds struct {
	Messages      *clitext.Messages
	Language      func() i18n.Language
	Roster        Roster
	Conversations Conversations
}

// Reads returns the commands that read sessions, each under the name that name gives it.
func Reads(name func(verb string) command.Name, needs ReadNeeds) []command.Command {
	return []command.Command{
		command.Leaf(name(verbList), contracts.EffectRead, needs.list).
			Core(true).Role(contracts.RoleViewer).Sessions(command.SessionAll).Reach(contracts.UIReachAll()),
		command.Leaf(name(verbWho), contracts.EffectRead, needs.who).
			Core(true).Role(contracts.RoleViewer).Sessions(command.SessionAll).SessionParam(paramName).
			Param(paramName, clitext.CmdParamSessionName, true),
		command.Leaf(name(verbLog), contracts.EffectRead, needs.log).
			Core(true).Role(contracts.RoleViewer).Sessions(command.SessionAll).SessionParam(paramName).
			Param(paramName, clitext.CmdParamSessionName, true).
			Param(paramLimit, clitext.CmdParamSessionLogLimit, false),
		command.Leaf(name(verbHistory), contracts.EffectRead, needs.history).
			Core(true).Role(contracts.RoleViewer).Sessions(command.SessionAll).SessionParam(paramName).
			Param(paramName, clitext.CmdParamSessionName, true).
			Param(paramSince, clitext.CmdParamSessionHistorySince, false),
		command.Leaf(name(verbGetMode), contracts.EffectRead, needs.mode).
			Role(contracts.RoleViewer).SessionParam(paramName).
			Param(paramName, clitext.CmdParamSessionName, true),
	}
}

func (n ReadNeeds) list(ctx context.Context, input command.Input) (contracts.Result, error) {
	if input.JSON {
		return cli.JSONText(cli.Rows(n.Roster.DetailedRows(ctx))), nil
	}
	return shown(cli.Rows(n.Roster.Rows()), n.listText(n.Roster.Entries())), nil
}

func (n ReadNeeds) listText(entries []roster.Entry) string {
	if len(entries) == 0 {
		return n.text(clitext.SessionListEmpty, nil)
	}
	var out strings.Builder
	out.WriteString(n.text(clitext.SessionListHeader, nil) + "\n")
	for _, entry := range entries {
		fmt.Fprintf(&out, "• %s (%s) %s", entry.Name, entry.Type, entry.Channel)
		if entry.PullRequest.Number != 0 {
			out.WriteString(" " + n.pullRequestText(entry.PullRequest))
		}
		out.WriteString("\n")
	}
	return out.String()
}

func (n ReadNeeds) pullRequestText(pull roster.PullRequest) string {
	return n.text(clitext.SessionListPullRequest, clitext.Params{
		clitext.ParamNumber: pull.Number,
		clitext.ParamState:  n.text(clitext.PullRequestStateKey(pull.State, pull.Draft), nil),
	})
}

func (n ReadNeeds) who(ctx context.Context, input command.Input) (contracts.Result, error) {
	name, given := input.Lookup(paramName)
	if !given {
		return contracts.Result{}, errMissingName
	}
	if input.JSON {
		row, found := n.Roster.DetailedRow(ctx, name)
		if !found {
			return contracts.Result{}, &roster.NotFoundError{Name: name}
		}
		return cli.JSONText(row), nil
	}
	row, found := n.Roster.Row(name)
	if !found {
		return contracts.Result{}, &roster.NotFoundError{Name: name}
	}
	return shown(row, n.whoText(name, n.Roster.Participants(name))), nil
}

func (n ReadNeeds) whoText(name string, ids []string) string {
	if len(ids) == 0 {
		return n.text(clitext.SessionWhoEmpty, nil)
	}
	var out strings.Builder
	out.WriteString(n.text(clitext.SessionWhoHeader, clitext.Params{clitext.ParamName: name}) + "\n")
	for _, id := range ids {
		fmt.Fprintf(&out, "• <@%s>\n", id)
	}
	return out.String()
}

func (n ReadNeeds) mode(_ context.Context, input command.Input) (contracts.Result, error) {
	name, given := input.Lookup(paramName)
	if !given {
		return contracts.Result{}, errMissingName
	}
	mode, found := n.Roster.Mode(name)
	if !found {
		return contracts.Result{}, &roster.NotFoundError{Name: name}
	}
	return contracts.DataResult(mode), nil
}

func (n ReadNeeds) text(key clitext.Key, params clitext.Params) string {
	return n.Messages.Line(n.Language(), key, params)
}

func shown(value any, text string) contracts.Result {
	return cli.Rendered(value, func(*clitext.Messages, i18n.Language) (string, error) { return text, nil })
}
