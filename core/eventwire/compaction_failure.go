package eventwire

import (
	"fmt"

	"github.com/Herrscherd/herrscher-contracts/protocol"
)

// CompactionFailure is the payload of a compaction_failed event.
type CompactionFailure = protocol.CompactionFailure

// DecodeCompactionFailure reads the payload carried in the value of a compaction_failed event.
func DecodeCompactionFailure(value string) (CompactionFailure, error) {
	failure, err := decodeCompactionPayload[CompactionFailure](value)
	if err != nil {
		return CompactionFailure{}, fmt.Errorf("decode compaction failure: %w", err)
	}
	return failure, nil
}
