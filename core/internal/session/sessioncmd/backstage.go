package sessioncmd

import (
	"context"
	"strconv"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/backstage"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
	"github.com/Herrscherd/herrscher/core/internal/slug"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	verbBackstage         = "backstage"
	backstageDefaultLimit = 200
)

var errBackstageLimit = localized.NewSentinel(clitext.HostFaultBackstageLimit, "the --limit of session backstage must be a non-negative integer, 0 for every entry")

// BackstageReader reads what a session and its sub-agents told each other.
type BackstageReader interface {
	Read(ctx context.Context, session string, limit int) (backstage.View, error)
}

type backstageRow struct {
	Date string         `json:"date"`
	From string         `json:"from"`
	To   string         `json:"to"`
	Kind exchange.Genre `json:"kind"`
	Text string         `json:"text"`
}

type backstageReply struct {
	Session    string         `json:"session"`
	Limit      int            `json:"limit"`
	Truncated  bool           `json:"truncated"`
	Hidden     bool           `json:"hidden"`
	Unreadable int            `json:"unreadable"`
	Entries    []backstageRow `json:"entries"`
}

// Backstage returns the command that shows the exchanges of a session with its sub-agents.
func Backstage(name func(verb string) contracts.Name, reader BackstageReader) contracts.LeafNode {
	return contracts.Leaf(name(verbBackstage), contracts.EffectRead, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		limit, err := backstageLimit(input)
		if err != nil {
			return contracts.Result{}, err
		}
		view, err := reader.Read(ctx, slug.Of(input.Get(paramName)), limit)
		if err != nil {
			return contracts.Result{}, err
		}
		return cli.JSONText(backstageReplyOf(view)), nil
	}).Role(contracts.RoleViewer).Sessions(contracts.SessionReads).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true).
		Param(paramLimit, clitext.CmdParamSessionBackstageLimit, false)
}

func backstageLimit(input contracts.Input) (int, error) {
	raw, given := input.Lookup(paramLimit)
	if !given {
		return backstageDefaultLimit, nil
	}
	limit, err := strconv.Atoi(raw)
	if err != nil || limit < 0 {
		return 0, errBackstageLimit
	}
	return limit, nil
}

func backstageReplyOf(view backstage.View) backstageReply {
	reply := backstageReply{
		Session: view.Session, Limit: view.Limit, Truncated: view.Truncated, Hidden: view.Hidden, Unreadable: view.Unreadable,
	}
	for _, line := range view.Lines {
		reply.Entries = append(reply.Entries, backstageRow(line))
	}
	return reply
}
