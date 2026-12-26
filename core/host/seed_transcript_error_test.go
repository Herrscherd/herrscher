package host

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func TestSeedTranscriptWriteErrorReachesTheTurn(t *testing.T) {
	runtime := oneShotSeedRuntime{
		persists: newPersistWrites(),
		messages: clitext.NewMessages(),
		record:   func(string, transcripts.Entry) error { return errTraceRefused },
	}
	sink, _ := seedSink(state.Session{Person: authz.LocalPersonID, Name: "main"}, runtime)

	if err := sink.Transcript(transcripts.Entry{Role: "user", Text: "question"}); !errors.Is(err, errTraceRefused) {
		t.Fatalf("Transcript returned %v, want the refused write to reach the turn", err)
	}
}
