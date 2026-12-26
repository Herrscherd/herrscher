package host

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestSeedTranscriptWriteErrorReachesTheTurn(t *testing.T) {
	runtime := oneShotSeedRuntime{
		persists: newPersistWrites(),
		messages: clitext.NewMessages(),
		record:   func(string, state.TranscriptEntry) error { return errTraceRefused },
	}
	driver, _ := seedDriver(state.Session{Person: authz.LocalPersonID, Name: "main"}, runtime)

	if err := driver.sink.Transcript(state.TranscriptEntry{Role: "user", Text: "question"}); !errors.Is(err, errTraceRefused) {
		t.Fatalf("Transcript returned %v, want the refused write to reach the turn", err)
	}
}
