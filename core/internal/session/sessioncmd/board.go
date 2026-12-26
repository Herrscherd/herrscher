package sessioncmd

import (
	"context"
	"encoding/json"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/board"
)

const (
	verbInfo       = "info"
	verbOverview   = "overview"
	verbScrollback = "scrollback"
	verbSeen       = "seen"
)

// Infos reads the sessions as the gateways show them.
type Infos interface {
	All(ctx context.Context) []contracts.SessionInfo
	Scrollback(name string) []contracts.ScrollbackLine
}

// Board reads where each session stands.
type Board interface {
	Rows(ctx context.Context) []board.Row
}

// Looks records that a person looks at a session.
type Looks interface {
	Mark(name string)
}

// BoardNeeds is what the commands of the sessions board ask of their host.
type BoardNeeds struct {
	Language func() i18n.Language
	Infos    Infos
	Board    Board
	Looks    Looks
}

type boardRow struct {
	Name       string      `json:"name"`
	Title      string      `json:"title,omitempty"`
	Vendor     string      `json:"vendor"`
	Host       string      `json:"host"`
	Branch     string      `json:"branch"`
	Account    string      `json:"account"`
	Gateways   []string    `json:"gateways"`
	State      board.State `json:"state"`
	Cost       *float64    `json:"cost,omitempty"`
	LastTs     string      `json:"last_ts,omitempty"`
	LastDoneTs string      `json:"last_done_ts,omitempty"`
	LastText   string      `json:"last_text,omitempty"`
	Incomplete bool        `json:"incomplete,omitempty"`
}

// BoardCommands returns the commands a screen shows the sessions with, each under the name that name gives it.
func BoardCommands(name func(verb string) contracts.Name, needs BoardNeeds) []contracts.Command {
	return []contracts.Command{
		contracts.Leaf(name(verbInfo), contracts.EffectRead, needs.info).
			Core(true).Role(contracts.RoleViewer).Sessions(contracts.SessionAll),
		contracts.Leaf(name(verbOverview), contracts.EffectRead, needs.overview).
			Role(contracts.RoleOperator).Reach(contracts.UIReachAll()),
		contracts.Leaf(name(verbScrollback), contracts.EffectRead, needs.scrollback).
			Role(contracts.RoleViewer).Sessions(contracts.SessionAll).SessionParam(paramName).
			Param(paramName, clitext.CmdParamSessionName, true),
		contracts.Leaf(name(verbSeen), contracts.EffectWrite, needs.seen).
			Role(contracts.RoleOperator).Access(authz.SessionResource).SessionParam(paramName).
			Param(paramName, clitext.CmdParamSessionName, true),
	}
}

func (n BoardNeeds) info(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
	return encoded(n.Infos.All(ctx))
}

func (n BoardNeeds) overview(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
	rows := n.Board.Rows(ctx)
	shownRows := make([]boardRow, 0, len(rows))
	for idx := range rows {
		shownRows = append(shownRows, boardRow(rows[idx]))
	}
	return encoded(shownRows)
}

func (n BoardNeeds) scrollback(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	lines := n.Infos.Scrollback(input.Get(paramName))
	lang := clitext.CallerLanguage(ctx, n.Language)
	for idx := range lines {
		if lines[idx].Notice != nil && lines[idx].Text == "" {
			lines[idx].Text = clitext.RenderNotice(lang, *lines[idx].Notice)
		}
	}
	return encoded(lines)
}

func (n BoardNeeds) seen(_ context.Context, input contracts.Input) (contracts.Result, error) {
	n.Looks.Mark(input.Get(paramName))
	return contracts.Result{}, nil
}

func encoded(value any) (contracts.Result, error) {
	text, err := json.Marshal(value)
	return contracts.DataResult(string(text)), err
}
