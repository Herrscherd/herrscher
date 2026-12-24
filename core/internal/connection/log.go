package connection

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

// How many calls a reader gets when they ask for no number, and the most they can ask for.
const (
	LogDefault = 50
	LogMaximum = 500
)

// ErrLogNone reports a caller who asks for the log of every connection and manages none.
var ErrLogNone = localized.NewSentinel(clitext.HostConnectionLogNone, "herrscher: no connection you can manage")

// Journal keeps the calls made through each connection. Read returns the last ones, HasCalls reports whether there is any, and both Read and SkippedLines count the lines too long to read back.
type Journal interface {
	Read(connID string, limit int) (calls []json.RawMessage, skipped int, err error)
	HasCalls(connID string) (bool, error)
	SkippedLines(connID string) (int, error)
}

// Calls are the last calls made through a connection. Truncated says that there are some, and that none is given because the other connections took the whole limit.
type Calls struct {
	Connection string            `json:"connection"`
	Calls      []json.RawMessage `json:"calls"`
	Skipped    int               `json:"skipped"`
	Truncated  bool              `json:"truncated"`
}

// Log reads the calls made through the connections the caller manages.
type Log struct {
	rights  *Rights
	journal Journal
}

// NewLog builds the log over the journal of the calls.
func NewLog(rights *Rights, journal Journal) *Log {
	return &Log{rights: rights, journal: journal}
}

// Of returns the last calls of one connection.
func (l *Log) Of(ctx context.Context, connID string, limit int) (Calls, error) {
	if err := l.rights.Require(ctx, connID); err != nil {
		return Calls{}, logRefusal(err)
	}
	return l.last(connID, limit)
}

// All returns the last calls of every connection the caller manages, up to limit for each and LogMaximum in all.
func (l *Log) All(ctx context.Context, limit int) ([]Calls, error) {
	targets, err := l.managed(ctx)
	if err != nil {
		return nil, err
	}
	groups := make([]Calls, 0, len(targets))
	remaining := LogMaximum
	for _, connID := range targets {
		group, readErr := l.within(connID, min(limit, remaining))
		if readErr != nil {
			return nil, readErr
		}
		remaining -= len(group.Calls)
		groups = append(groups, group)
	}
	return groups, nil
}

func (l *Log) managed(ctx context.Context) ([]string, error) {
	manages, err := l.rights.Managed(ctx)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, mark := range l.rights.holdings.SnapshotConnectionMarks() {
		if manages(mark.ID) {
			ids = append(ids, mark.ID)
		}
	}
	if len(ids) == 0 {
		return nil, ErrLogNone
	}
	slices.Sort(ids)
	return slices.Compact(ids), nil
}

func (l *Log) within(connID string, limit int) (Calls, error) {
	if limit > 0 {
		return l.last(connID, limit)
	}
	hasCalls, err := l.journal.HasCalls(connID)
	if err != nil {
		return Calls{}, err
	}
	skipped, err := l.journal.SkippedLines(connID)
	if err != nil {
		return Calls{}, err
	}
	return Calls{Connection: connID, Calls: []json.RawMessage{}, Skipped: skipped, Truncated: hasCalls}, nil
}

func (l *Log) last(connID string, limit int) (Calls, error) {
	calls, skipped, err := l.journal.Read(connID, limit)
	if err != nil {
		return Calls{}, err
	}
	if calls == nil {
		calls = []json.RawMessage{}
	}
	return Calls{Connection: connID, Calls: calls, Skipped: skipped}, nil
}
