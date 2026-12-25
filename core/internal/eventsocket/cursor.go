package eventsocket

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net"
	"time"

	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/internal/obs"
)

const (
	cursorWait  = 200 * time.Millisecond
	cursorBytes = 1024
)

type cursorOutcome int

const (
	cursorAbsent cursorOutcome = iota
	cursorSilent
	cursorGiven
	cursorUnreadable
)

func readCursor(conn net.Conn) (protocol.EventCursor, cursorOutcome) {
	var cursor protocol.EventCursor
	if conn.SetReadDeadline(time.Now().Add(cursorWait)) != nil {
		return cursor, cursorAbsent
	}
	line, err := bufio.NewReader(io.LimitReader(conn, cursorBytes)).ReadBytes('\n')
	obs.LogCleanup(conn.SetReadDeadline(time.Time{}))
	var timeout net.Error
	if len(line) == 0 && errors.As(err, &timeout) && timeout.Timeout() {
		return cursor, cursorSilent
	}
	return parseCursor(line, err)
}

func parseCursor(line []byte, err error) (protocol.EventCursor, cursorOutcome) {
	var cursor protocol.EventCursor
	switch {
	case len(line) == 0:
		return cursor, cursorAbsent
	case !lineEnded(line, err) || !isJSONObject(line) || json.Unmarshal(line, &cursor) != nil:
		return cursor, cursorUnreadable
	case cursor.Session == "" && cursor.Since != nil:
		return cursor, cursorUnreadable
	case cursor.Session == "":
		return cursor, cursorAbsent
	}
	return cursor, cursorGiven
}

func lineEnded(line []byte, err error) bool {
	if err == nil {
		return true
	}
	return errors.Is(err, io.EOF) && len(line) < cursorBytes
}

func isJSONObject(line []byte) bool {
	trimmed := bytes.TrimSpace(line)
	return len(trimmed) > 0 && trimmed[0] == '{'
}
