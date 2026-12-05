package eventwire

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// ErrNotPayload reports a compaction payload that is not a JSON object: a bare trigger an older daemon wrote, or nothing at all.
var ErrNotPayload = errors.New("compaction payload is not a JSON object")

func decodeCompactionPayload[T any](value string) (T, error) {
	var payload T
	text := strings.TrimSpace(value)
	if !strings.HasPrefix(text, "{") {
		return payload, fmt.Errorf("read compaction payload: %w", ErrNotPayload)
	}
	if err := json.Unmarshal([]byte(text), &payload); err != nil {
		return payload, fmt.Errorf("read compaction payload: %w", err)
	}
	return payload, nil
}
