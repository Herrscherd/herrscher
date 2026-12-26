package relay

import "github.com/Herrscherd/herrscher/core/internal/connection"

// Calls reads back the calls journalled for each connection. It holds none until a journal is attached to the hub.
type Calls struct {
	hub *Hub
}

// NewCalls reads the journal attached to hub.
func NewCalls(hub *Hub) Calls {
	return Calls{hub: hub}
}

// Read returns the last calls of a connection, and how many lines could not be read.
func (c Calls) Read(connID string, limit int) ([]connection.Record, int, error) {
	journal := c.hub.journalled()
	if journal == nil {
		return nil, 0, nil
	}
	calls, skipped, err := journal.Read(connID, limit)
	if err != nil {
		return nil, 0, err
	}
	records := make([]connection.Record, 0, len(calls))
	for _, call := range calls {
		records = append(records, connection.Record(call))
	}
	return records, skipped, nil
}

// HasCalls reports whether a connection has a journalled call.
func (c Calls) HasCalls(connID string) (bool, error) {
	journal := c.hub.journalled()
	if journal == nil {
		return false, nil
	}
	return journal.HasCalls(connID)
}

// SkippedLines returns how many journal lines of a connection could not be read.
func (c Calls) SkippedLines(connID string) (int, error) {
	journal := c.hub.journalled()
	if journal == nil {
		return 0, nil
	}
	return journal.SkippedLines(connID)
}
