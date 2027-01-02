package memorycmd

import (
	"context"
	"fmt"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	contractsmemory "github.com/Herrscherd/herrscher-contracts/memory"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/memory"
)

type location struct {
	contractsmemory.Location
}

func (l location) RenderText(*clitext.Messages, i18n.Language) (string, error) {
	if l.Link != "" {
		return l.Link, nil
	}
	return l.File, nil
}

func (commands) locate(ctx context.Context, held contractsmemory.Memory, input command.Input) (contracts.Result, error) {
	locator, ok := held.(contractsmemory.Locator)
	if !ok {
		return contracts.Result{}, ErrLocateUnsupported
	}
	place, err := locator.Locate(ctx, input.Get(paramKey))
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(location{Location: place}), nil
}

func (c commands) search(ctx context.Context, held contractsmemory.Memory, input command.Input) (contracts.Result, error) {
	hits, err := held.Search(ctx, contractsmemory.Query{
		Text:       input.Get(paramText),
		Ranked:     true,
		Limit:      cli.Limit(input, paramLimit, searchLimit),
		IncludeRaw: input.Bool(paramRaw),
	})
	if err != nil {
		return contracts.Result{}, err
	}
	if len(hits) == 0 {
		return c.said(clitext.HostMemorySearchNone, nil), nil
	}
	lines := make([]string, len(hits))
	for index := range hits {
		lines[index] = fmt.Sprintf("%s\t[%s]\t%s", hits[index].Key, hits[index].Kind, hits[index].Title)
	}
	return contracts.DataResult(strings.Join(lines, "\n")), nil
}

type listedMemory struct {
	ID             string                   `json:"id"`
	Scope          memory.Scope             `json:"scope"`
	Kind           contractsmemory.NodeKind `json:"kind"`
	Title          string                   `json:"title"`
	Summary        string                   `json:"summary,omitempty"`
	Date           string                   `json:"date,omitempty"`
	Recalls        *int                     `json:"recalls,omitempty"`
	LastRecalledAt time.Time                `json:"lastRecalledAt,omitzero"`
}

type recalledToday struct {
	Memories int `json:"memories"`
	Turns    int `json:"turns"`
}

type listing struct {
	Memories       []listedMemory `json:"memories"`
	Total          int            `json:"total"`
	Truncated      bool           `json:"truncated"`
	Globals        int            `json:"globals"`
	RecalledToday  *recalledToday `json:"recalledToday,omitempty"`
	RecallsWarning string         `json:"recallsWarning,omitempty"`
}

type shownMemory struct {
	Key   string                   `json:"key"`
	Kind  contractsmemory.NodeKind `json:"kind"`
	Title string                   `json:"title"`
	Body  string                   `json:"body"`
}

func (c commands) list(ctx context.Context, held contractsmemory.Memory, input command.Input) (contracts.Result, error) {
	found, err := c.Shelf.List(ctx, held, cli.Limit(input, paramLimit, cli.ListLimit))
	if err != nil {
		return contracts.Result{}, err
	}
	rows := make([]listedMemory, len(found.Memories))
	for index := range found.Memories {
		rows[index] = listed(&found.Memories[index])
	}
	shown := listing{Memories: rows, Total: found.Total, Truncated: found.Truncated(), Globals: found.Globals}
	if found.Recalled != nil {
		shown.RecalledToday = &recalledToday{Memories: found.Recalled.Memories, Turns: found.Recalled.Turns}
	}
	if found.Uncounted {
		shown.RecallsWarning = c.Messages.For(c.Language()).Text(clitext.HostFaultMemoryRecallsUnreadable, clitext.Params{clitext.ParamPath: c.LedgerPath})
	}
	return cli.JSONText(shown), nil
}

func (c commands) show(ctx context.Context, held contractsmemory.Memory, input command.Input) (contracts.Result, error) {
	found, err := c.Shelf.Show(ctx, held, input.Get(paramKey))
	if err != nil {
		return contracts.Result{}, err
	}
	shown := shownMemory(found)
	return cli.Rendered(shown, func(*clitext.Messages, i18n.Language) (string, error) {
		return shown.Body, nil
	}), nil
}

func listed(found *memory.Listed) listedMemory {
	row := listedMemory{ID: found.Key, Scope: found.Scope, Kind: found.Kind, Title: found.Title, Summary: found.Summary, Date: found.Date}
	if found.Recalled != nil {
		row.Recalls = &found.Recalled.Recalls
		row.LastRecalledAt = found.Recalled.Last
	}
	return row
}
