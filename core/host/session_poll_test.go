package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
)

func TestAReplyTypedInTheSalonReachesTheSession(t *testing.T) {
	driver := testDriver(driverNeeds{name: "alpha"})
	reply := gateway.Message{ID: "m1", AuthorName: "Shan", AuthorID: "u1", Content: "oui"}
	readSalon(t, driver, followProbeKind, newCursorReader(3, nil, []gateway.Message{reply}))
	item, ok := driver.Backlog.Next()
	if !ok {
		t.Fatal("the reply typed in the salon did not reach the session queue")
	}
	if eventview.Of(item.Event).Text != "oui" || item.Origin != (contracts.Conversation{Gateway: followProbeKind, ID: "S1"}) {
		t.Fatalf("queued %q from %+v, want the reply from the salon of the gateway", eventview.Of(item.Event).Text, item.Origin)
	}
}
