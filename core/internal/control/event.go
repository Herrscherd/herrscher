package control

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// ErrMalformedEventLine reports a line of the event stream that is not one JSON event.
var ErrMalformedEventLine = errors.New("control: malformed event line")

// WriteEvent encodes e as a single JSON line (newline-terminated). encoding/json
// escapes any newline inside a field, so one Event is always one line.
func WriteEvent(dst io.Writer, e contracts.Event) error {
	payload, err := json.Marshal(e)
	if err != nil {
		return err
	}
	payload = append(payload, '\n')
	_, err = dst.Write(payload)
	return err
}

const (
	scanInitialBuffer = 64 * 1024
	scanMaxLine       = 1024 * 1024
)

// ScanEvents decodes events from r and passes each one to fn until r ends or fn fails.
// ScanEvents passes each event read from r to handle and rejects a malformed line.
func ScanEvents(r io.Reader, handle func(contracts.Event) error) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, scanInitialBuffer), scanMaxLine)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		event, err := contracts.DecodeEvent([]byte(line))
		if err != nil {
			return fmt.Errorf("%w: %w", ErrMalformedEventLine, err)
		}
		if err := handle(event); err != nil {
			return err
		}
	}
	return scanner.Err()
}
