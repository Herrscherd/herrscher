package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/usage"
)

func TestAFreeTextNoteReadsAsAnUnknownFailure(t *testing.T) {
	entry := compactionOf(usage.LastCompaction{Outcome: contracts.CompactFailed, Note: `Get "https://h.test/v1?api_key=XYZ": refused`})
	if entry.Key != clitext.HealthNoteUnknown {
		t.Fatalf("key = %q, want %q", entry.Key, clitext.HealthNoteUnknown)
	}
}
