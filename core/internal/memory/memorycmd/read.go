package memorycmd

import (
	"context"
	"fmt"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/memory"
)

type location struct {
	contracts.Location
}

func (l location) RenderText(*clitext.Messages, i18n.Language) (string, error) {
	if l.Link != "" {
		return l.Link, nil
	}
	return l.File, nil
}

func (commands) locate(ctx context.Context, held contracts.Memory, input contracts.Input) (contracts.Result, error) {
	locator, ok := held.(contracts.Locator)
	if !ok {
		return contracts.Result{}, ErrLocateUnsupported
	}
	place, err := locator.Locate(ctx, input.Get(paramKey))
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(location{Location: place}), nil
}

func (c commands) search(ctx context.Context, held contracts.Memory, input contracts.Input) (contracts.Result, error) {
	hits, err := held.Search(ctx, contracts.Query{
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
	ID             string       `json:"id"`
	Scope          memory.Scope `json:"scope"`
	Title          string       `json:"title"`
	Date           string       `json:"date,omitempty"`
	Recalls        *int         `json:"recalls,omitempty"`
	LastRecalledAt time.Time    `json:"lastRecalledAt,omitzero"`
}

type listing struct {
	Memories       []listedMemory `json:"memories"`
	Total          int            `json:"total"`
	Truncated      bool           `json:"truncated"`
	RecallsWarning string         `json:"recallsWarning,omitempty"`
}

func (c commands) list(ctx context.Context, held contracts.Memory, input contracts.Input) (contracts.Result, error) {
	nodes, err := held.Search(ctx, contracts.Query{Kinds: memory.Kinds()})
	if err != nil {
		return contracts.Result{}, err
	}
	entries := memory.Catalogue(nodes)
	shown := entries[:min(cli.Limit(input, paramLimit, cli.ListLimit), len(entries))]
	counts, warning := c.counts()
	rows := make([]listedMemory, len(shown))
	for index := range shown {
		rows[index] = listed(&shown[index], &counts)
	}
	return cli.JSONText(listing{Memories: rows, Total: len(entries), Truncated: len(shown) < len(entries), RecallsWarning: warning}), nil
}

func listed(entry *memory.Entry, counts *memory.Counts) listedMemory {
	row := listedMemory{ID: entry.Key, Scope: entry.Scope, Title: entry.Title, Date: entry.Date}
	if tally, known := counts.Of(entry.Key); known {
		row.Recalls = &tally.Recalls
		row.LastRecalledAt = tally.Last
	}
	return row
}

func (c commands) counts() (memory.Counts, string) {
	counts, err := c.Ledger.Read()
	if err == nil {
		return counts, ""
	}
	path := c.Ledger.Path()
	c.Log.Warn("memory recall ledger unreadable: memory list shows no recall counts", "path", path, "err", err)
	return memory.Counts{}, c.Messages.For(c.Language()).Text(clitext.HostFaultMemoryRecallsUnreadable, clitext.Params{clitext.ParamPath: path})
}
