package host

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestATapIsRefusedOnceTheSeedShutsItsGate(t *testing.T) {
	var published []string
	runtime := oneShotSeedRuntime{asked: seedDesk(t), persists: newPersistWrites(), messages: clitext.NewMessages(), publish: func(_ string, event contracts.Event) {
		published = append(published, eventview.Of(event).Text)
	}}
	sess := state.Session{Person: authz.LocalPersonID, Name: "window"}
	driver, gate := seedDriver(sess, runtime)

	driver.Voice.Publish(contracts.Event{Body: contracts.StatusTextEvent{Text: "before"}})
	gate.Shut()
	driver.Voice.Publish(contracts.Event{Body: contracts.StatusTextEvent{Text: "during consolidation"}})

	if len(published) != 1 || published[0] != "before" {
		t.Fatalf("published = %v, want only the tap admitted before the gate shut", published)
	}
}

func TestAResumeTokenIsRefusedOnceTheSeedShutsItsGate(t *testing.T) {
	var resumed []string
	runtime := oneShotSeedRuntime{asked: seedDesk(t), persists: newPersistWrites(), messages: clitext.NewMessages(), resume: func(_, token string) {
		resumed = append(resumed, token)
	}}
	sess := state.Session{Person: authz.LocalPersonID, Name: "window"}
	sink, gate := seedSink(sess, runtime)

	sink.Marks.Finished("turn-1", "before")
	gate.Shut()
	sink.Marks.Finished("turn-2", "during consolidation")

	if len(resumed) != 1 || resumed[0] != "before" {
		t.Fatalf("resumed = %v, want only the token admitted before the gate shut", resumed)
	}
}
