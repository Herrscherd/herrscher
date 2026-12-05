package eventwire

import (
	"fmt"

	"github.com/Herrscherd/herrscher-contracts/protocol"
)

// CompactionDone is the payload of a compaction_done event.
type CompactionDone = protocol.CompactionDone

// DecodeCompactionDone reads the payload carried in the value of a compaction_done event.
func DecodeCompactionDone(value string) (CompactionDone, error) {
	done, err := decodeCompactionPayload[CompactionDone](value)
	if err != nil {
		return CompactionDone{}, fmt.Errorf("decode compaction done: %w", err)
	}
	return done, nil
}
