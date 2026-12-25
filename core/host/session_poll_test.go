package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestAReplyTypedInTheSalonReachesTheSession(t *testing.T) {
	driver := newSessionDriver(clitext.NewMessages(), "alpha", nil, nil, nil, nil)
	reply := contracts.Message{ID: "m1", AuthorName: "Shan", AuthorID: "u1", Content: "oui"}
	readSalon(t, driver, followProbeKind, "S1", newCursorReader(3, nil, []contracts.Message{reply}))
	item, ok := driver.queue.Take()
	if !ok {
		t.Fatal("the reply typed in the salon did not reach the session queue")
	}
	if item.ev.Text != "oui" || item.origin != (contracts.Conversation{Gateway: followProbeKind, ID: "S1"}) {
		t.Fatalf("queued %q from %+v, want the reply from the salon of the gateway", item.ev.Text, item.origin)
	}
}
